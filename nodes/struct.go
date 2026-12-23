package nodes

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/EliCDavis/polyform/refutil"
	"github.com/EliCDavis/polyform/utils"
)

type inputVersions interface {
	inputVersions() string
	refreshInputVersions() string
}

// ============================================================================
type outputPortBuilder interface {
	build(node Node, cache *structOutputCache, data any, functionName, displayName string, mutex *sync.Mutex) OutputPort
}

type structOutputCache struct {
	versioner inputVersions
	mu        sync.Mutex
	cache     map[string]cachedStructOutput
	rank      atomic.Pointer[rankMemo]
	liftedArg atomic.Pointer[rankMemo]
}

type rankMemo struct {
	generation uint64
	rank       liftRank
}

// A cold output has no inputs to compare. Resolving their identities can
// execute dynamic ports, even in an unbound subgraph in the editor.
func (soc *structOutputCache) hasResult(key string) bool {
	soc.mu.Lock()
	defer soc.mu.Unlock()
	_, ok := soc.cache[key]
	return ok
}

// While outdated, Version promises the number the next value will carry.
// A consumer can record that promise while still holding the old value, so
// a promise is tied to the inputs it was made for and is never handed out
// again for different ones.
func (soc *structOutputCache) Version(key string) int {
	if !soc.hasResult(key) {
		return -1
	}
	now := soc.versioner.inputVersions()

	soc.mu.Lock()
	defer soc.mu.Unlock()

	val, ok := soc.cache[key]
	if !ok {
		return -1
	}

	if now == val.nodeInputVersions {
		if val.promised > val.version {
			val.version = val.promised
			soc.cache[key] = val
		}
		return val.version
	}

	if val.promised <= val.version || val.promisedFor != now {
		val.promised = max(val.version, val.promised) + 1
		val.promisedFor = now
		soc.cache[key] = val
	}
	return val.promised
}

func (soc *structOutputCache) Outdated(key string) bool {
	if !soc.hasResult(key) {
		return true
	}
	now := soc.versioner.inputVersions()

	soc.mu.Lock()
	defer soc.mu.Unlock()

	val, ok := soc.cache[key]
	return !ok || val.nodeInputVersions != now
}

func (soc *structOutputCache) Cache(key string, val any) {
	// Every input has just been evaluated, so their versions are settled;
	// a memo taken before they ran could still hold a first-run -1.
	inputVersions := soc.versioner.refreshInputVersions()

	soc.mu.Lock()
	defer soc.mu.Unlock()

	newVersion := 0
	if prev, ok := soc.cache[key]; ok {
		switch {
		case prev.promised > prev.version && prev.promisedFor == inputVersions:
			newVersion = prev.promised
		default:
			newVersion = max(prev.version, prev.promised) + 1
		}
	}

	soc.cache[key] = cachedStructOutput{
		nodeInputVersions: inputVersions,
		val:               val,
		version:           newVersion,
	}
}

func (soc *structOutputCache) Get(key string) any {
	soc.mu.Lock()
	defer soc.mu.Unlock()
	return soc.cache[key].val
}

type cachedStructOutput struct {
	nodeInputVersions string
	version           int
	val               any
	promised          int
	promisedFor       string
}

type StructOutput[T any] struct {
	displayName  string
	functionName string
	node         Node
	data         any
	val          T
	cache        *structOutputCache
	report       ExecutionReport
	mutex        *sync.Mutex
}

func (so StructOutput[T]) Name() string {
	return so.displayName
}

func (so StructOutput[T]) Node() Node {
	return so.node
}

func (so *StructOutput[T]) Value() T {
	so.mutex.Lock()
	defer so.mutex.Unlock()
	var val StructOutput[T]
	if !so.cache.Outdated(so.functionName) {
		val = so.cache.Get(so.functionName).(StructOutput[T])
	} else {
		fillDefaults(so.node)
		start := time.Now()
		so.call(&val)
		val.report.TotalTime = time.Since(start)
		self := val.report.TotalTime
		for _, v := range val.report.Steps {
			self -= v.Duration
		}
		val.report.SelfTime = &self
		so.cache.Cache(so.functionName, val)
	}
	return val.val
}

func (so *StructOutput[T]) call(val *StructOutput[T]) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		resolver := refutil.TypeResolution{IncludePackage: true, StripSinglePointer: true}
		panic(fmt.Errorf("%s.%s: %v", resolver.Resolve(so.data), so.functionName, r))
	}()
	refutil.CallStructMethod(so.data, so.functionName, val)
}

func (so StructOutput[T]) Version() int {
	return so.cache.Version(so.functionName)
}

func (so StructOutput[T]) Type() string {
	resolver := refutil.TypeResolution{
		IncludePackage:     true,
		IncludePointer:     true,
		StripSinglePointer: true,
	}
	v := new(T)
	return resolver.Resolve(v)
}

func (so StructOutput[T]) BuildProxyOutput(source ProxySource) OutputPort {
	return NewProxyOutput[T](source)
}

func (so StructOutput[T]) BuildDynamicOutput(source DynamicSource) OutputPort {
	return NewDynamicOutput[T](source)
}

func (so StructOutput[T]) BuildDynamicArrayOutput(source DynamicSource) OutputPort {
	return NewDynamicOutput[[]T](source)
}

func (so StructOutput[T]) Description() string {
	name := so.functionName + "Description"
	if refutil.HasMethod(so.data, name) {
		return refutil.CallStructMethod(so.data, name)[0].(string)
	}
	return ""
}

// >>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>
// Implementing ObservableExecution
// >>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>

// The report of executing the output function
func (so StructOutput[T]) ExecutionReport() ExecutionReport {

	// More song and dance of function return vs node return
	if !so.cache.Outdated(so.functionName) {
		val := so.cache.Get(so.functionName).(StructOutput[T])
		return val.report
	}
	return so.report
}

// >>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>
// Methods called by the actual function that builds the thing
//
// We do this circus act where the StructOutput returned from the function
// isn't the StructOutput we pass around to other nodes to use.
// >>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>

// Set the result of the output
func (so *StructOutput[T]) Set(v T) {
	so.val = v
}

func (so *StructOutput[T]) CaptureError(err error) {
	if err == nil {
		return
	}

	so.report.Errors = append(so.report.Errors, err.Error())
}

func (so *StructOutput[T]) CaptureTiming(title string, timing time.Duration) {
	so.report.Steps = append(so.report.Steps, StepTiming{
		Label:    title,
		Duration: timing,
	})
}

// <<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<<

func (so *StructOutput[T]) build(node Node, cache *structOutputCache, data any, functionName, displayName string, mutex *sync.Mutex) OutputPort {
	return &StructOutput[T]{
		node:         node,
		data:         data,
		functionName: functionName,
		displayName:  displayName,
		cache:        cache,
		mutex:        mutex,
	}
}

// ============================================================================

type structArrayInput struct {
	node        Node
	data        dataProvider
	structField string
	displayName string
	datatype    string
}

func (si *structArrayInput) Clear() {
	refutil.SetStructField(si.data.Data(), si.structField, nil)
	Touch()
}

func (si structArrayInput) Node() Node {
	return si.node
}

func (si structArrayInput) Name() string {
	return si.displayName
}

func (so structArrayInput) Type() string {
	return so.datatype
}

func (si structArrayInput) Value() []OutputPort {
	return refutil.FieldValuesOfTypeInArray[OutputPort](si.data.Data())[si.structField]
	// return refutil.FieldValue[[]OutputPort](si.data.Data(), si.port)
}

func (si structArrayInput) Add(port OutputPort) error {
	refutil.AddToStructFieldArray(si.data.Data(), si.structField, port)
	Touch()
	return nil
}

func (si structArrayInput) Remove(port OutputPort) error {
	vals := refutil.FieldValuesOfTypeInArray[OutputPort](si.data.Data())[si.structField]
	for i, v := range vals {
		if v == port {
			refutil.RemoveFromStructFieldArray(si.data.Data(), si.structField, i)
			Touch()
			return nil
		}
	}
	return fmt.Errorf("array input port %s does not contain a reference to output port %s", si.Name(), port.Name())
}

func (si structArrayInput) Replace(index int, port OutputPort) error {
	count := len(si.Value())
	if index < 0 || index >= count {
		return fmt.Errorf("array input port %s has %d element(s), so there is no index %d to replace", si.Name(), count, index)
	}
	refutil.SetStructFieldArrayElement(si.data.Data(), si.structField, index, port)
	Touch()
	return nil
}

func (si structArrayInput) Description() string {
	return refutil.GetStructTag(si.data.Data(), si.structField, "description")
}

func (si structArrayInput) Advanced() bool {
	return advancedTag(si.data.Data(), si.structField)
}

// ============================================================================

type structInput struct {
	node        Node
	data        dataProvider
	structField string
	displayName string
	datatype    string
}

func (si *structInput) Clear() {
	refutil.SetStructField(si.data.Data(), si.structField, nil)
	Touch()
}

func (si structInput) Node() Node {
	return si.node
}

func (si structInput) Name() string {
	return si.displayName
}

func (so structInput) Type() string {
	return so.datatype
}

func (si structInput) Value() OutputPort {
	return refutil.FieldValue[OutputPort](si.data.Data(), si.structField)
}

func (si structInput) Set(port OutputPort) error {
	refutil.SetStructField(si.data.Data(), si.structField, port)
	Touch()
	return nil
}

func (si structInput) Description() string {
	return refutil.GetStructTag(si.data.Data(), si.structField, "description")
}

func (si structInput) Advanced() bool {
	return advancedTag(si.data.Data(), si.structField)
}

func (si structInput) Default() string {
	return refutil.GetStructTag(si.data.Data(), si.structField, "default")
}

// ============================================================================

// Hack to give input ports the ability to modify the Data field on a Struct
// without the Data field being a pointer.
type structDataProvider[T any] struct {
	Node *Struct[T]
}

func (sdp structDataProvider[T]) Data() any {
	return &sdp.Node.Data
}

type dataProvider interface {
	Data() any
}

// ============================================================================

type Struct[T any] struct {
	Data T

	outputCache *structOutputCache
	mutex       sync.Mutex
	versions    atomic.Pointer[versionsMemo]
	dynamic     atomic.Pointer[dynamicBindings]
}

// Inputs and Outputs both reach this under nothing stronger than a read
// lock, and two callers must not leave with different sets.
func (s *Struct[T]) bindings() *dynamicBindings {
	if existing := s.dynamic.Load(); existing != nil {
		return existing
	}
	s.dynamic.CompareAndSwap(nil, &dynamicBindings{})
	return s.dynamic.Load()
}

func (s *Struct[T]) DynamicTypes() map[string]string {
	return s.bindings().all()
}

type versionsMemo struct {
	generation uint64
	key        string
}

func (s *Struct[T]) Outputs() map[string]OutputPort {
	// if s.Data == nil {
	// 	var v T
	// 	s.Data = &v
	// }

	funcs := refutil.FuncArgumentsOfType[outputPortBuilder](s.Data)
	out := make(map[string]OutputPort)

	if s.outputCache == nil {
		s.outputCache = &structOutputCache{
			versioner: s,
			cache:     make(map[string]cachedStructOutput),
		}
	}

	var handleTypes map[string]reflect.Type

	for functionName, zero := range funcs {
		portName := utils.CamelCaseToSpaceCase(functionName)

		if _, isLifted := zero.(liftedHandle); isLifted {
			if handleTypes == nil {
				handleTypes = refutil.FuncArgumentTypes(s.Data)
			}
			handleType := handleTypes[functionName]
			elem, ok := patternOfLiftedHandle(handleType)
			if !ok {
				panic(fmt.Errorf("output %q takes %s, which no element type can be read out of", functionName, handleType))
			}

			port := &liftedOutput{
				node:         s,
				data:         &s.Data,
				functionName: functionName,
				displayName:  portName,
				elem:         elem,
				handleType:   handleType,
				cache:        s.outputCache,
				mutex:        &s.mutex,
			}
			out[portName] = port.buildPort()
			continue
		}

		if _, isDynamic := zero.(dynamicHandle); isDynamic {
			if handleTypes == nil {
				handleTypes = refutil.FuncArgumentTypes(s.Data)
			}
			handleType := handleTypes[functionName]
			pattern, ok := patternOfHandle(handleType)
			if !ok {
				panic(fmt.Errorf("output %q takes %s, which no type variable can be read out of", functionName, handleType))
			}

			port := &dynamicOutput{
				node:         s,
				data:         &s.Data,
				functionName: functionName,
				displayName:  portName,
				pattern:      pattern,
				handleType:   handleType,
				cache:        s.outputCache,
				mutex:        &s.mutex,
				bindings:     s.bindings(),
			}
			out[portName] = port.buildPort()
			continue
		}

		out[portName] = zero.build(s, s.outputCache, &s.Data, functionName, portName, &s.mutex)
	}

	return out
}

func (s *Struct[T]) Inputs() map[string]InputPort {
	nodeInputs := make(map[string]InputPort)

	// if s.Data == nil {
	// 	var v T
	// 	s.Data = &v
	// }

	refInput := refutil.GenericFieldTypes("nodes.Output", s.Data)
	for name, dataType := range refInput {
		portName := utils.CamelCaseToSpaceCase(name)
		nodeInputs[portName] = &structInput{
			node:        s,
			data:        &structDataProvider[T]{Node: s},
			displayName: portName,
			structField: name,
			datatype:    dataType,
		}
	}

	refArrInput := refutil.GenericFieldTypes("[]nodes.Output", s.Data)
	for name, dataType := range refArrInput {
		// nodeInputs = append(nodeInputs, Input{Name: name, Type: inputType, Array: true})
		portName := utils.CamelCaseToSpaceCase(name)
		nodeInputs[portName] = &structArrayInput{
			node:        s,
			data:        &structDataProvider[T]{Node: s},
			structField: name,
			displayName: portName,
			datatype:    dataType,
		}
	}

	for name, elem := range refutil.GenericFieldTypes(liftedPortFieldType, s.Data) {
		portName := utils.CamelCaseToSpaceCase(name)
		nodeInputs[portName] = &liftedInput{
			node:        s,
			data:        &structDataProvider[T]{Node: s},
			structField: name,
			displayName: portName,
			elem:        elem,
		}
	}

	for name, elem := range refutil.GenericFieldTypes(liftedPortArrayFieldType, s.Data) {
		portName := utils.CamelCaseToSpaceCase(name)
		nodeInputs[portName] = &liftedArrayInput{
			node:        s,
			data:        &structDataProvider[T]{Node: s},
			structField: name,
			displayName: portName,
			elem:        elem,
		}
	}

	for name, variable := range refutil.GenericFieldTypes(dynamicPortFieldType, s.Data) {
		portName := utils.CamelCaseToSpaceCase(name)
		nodeInputs[portName] = &dynamicInput{
			node:        s,
			data:        &structDataProvider[T]{Node: s},
			structField: name,
			displayName: portName,
			pattern:     dynamicPattern(variable),
			bindings:    s.bindings(),
		}
	}

	for name, variable := range refutil.GenericFieldTypes(dynamicPortArrayFieldType, s.Data) {
		portName := utils.CamelCaseToSpaceCase(name)
		nodeInputs[portName] = &dynamicArrayInput{
			node:        s,
			data:        &structDataProvider[T]{Node: s},
			structField: name,
			displayName: portName,
			pattern:     dynamicPattern(variable),
			bindings:    s.bindings(),
		}
	}

	return nodeInputs
}

// A proxy reports its own node but forwards the version of whatever sits
// behind it, so two sources at the same version look identical through it.
// The key has to name the port the value actually comes from.
func Identity(port OutputPort) string {
	source := Source(port)
	return identityAt(source, source.Version())
}

// A port nothing has evaluated (-1) was not read, so its first value (0) is no change to a consumer.
func inputIdentity(port OutputPort) string {
	source := Source(port)
	return identityAt(source, max(source.Version(), 0))
}

func identityAt(source OutputPort, version int) string {
	if _, proxy := source.(interface{ CurrentSource() OutputPort }); proxy {
		return fmt.Sprintf("%p:%s:unset:%d", source.Node(), source.Name(), version)
	}
	return fmt.Sprintf("%p:%s:%d", source.Node(), source.Name(), version)
}

// Source follows proxies to the port the value comes from; an unset proxy is its own source.
func Source(port OutputPort) OutputPort {
	for {
		proxy, ok := port.(interface{ CurrentSource() OutputPort })
		if !ok {
			return port
		}
		source := proxy.CurrentSource()
		if source == nil {
			return port
		}
		port = source
	}
}

// Memoized against the mutation generation: the walk to the leaves is
// exponential where upstream nodes are shared.
func (s *Struct[T]) inputVersions() string {
	generation := Generation()
	if memo := s.versions.Load(); memo != nil && memo.generation == generation {
		return memo.key
	}
	return s.refreshInputVersions()
}

func (s *Struct[T]) refreshInputVersions() string {
	generation := Generation()
	key := s.computeInputVersions()
	s.versions.Store(&versionsMemo{generation: generation, key: key})
	return key
}

func (s *Struct[T]) computeInputVersions() string {
	builder := strings.Builder{}
	inputs := utils.SortMapByKey(s.Inputs())

	for _, input := range inputs {

		switch v := input.Val.(type) {
		case SingleValueInputPort:
			val := v.Value()
			if val != nil {
				builder.WriteString(inputIdentity(val))
			} else {
				builder.WriteString("nil")
			}

		case ArrayValueInputPort:
			builder.WriteString("{")

			for _, val := range v.Value() {
				if val != nil {
					builder.WriteString(inputIdentity(val))
					builder.WriteString(",")
				} else {
					builder.WriteString("nil,")
				}
			}

			builder.WriteString("}")
		default:
		}

		builder.WriteString(";")
	}

	return builder.String()
}

func collapseCommonPackages(dirty string) string {
	result := dirty

	commonPackages := []string{
		"github.com/EliCDavis/vector/",
		"github.com/EliCDavis/polyform/drawing/",
		"github.com/EliCDavis/polyform/math/",
	}

	for _, pack := range commonPackages {
		vectorStart := strings.Index(dirty, pack)
		if vectorStart == -1 {
			continue
		}
		return result[:vectorStart] + dirty[vectorStart+len(pack):]
	}

	return result
}

func (sn Struct[T]) Name() string {
	name := refutil.GetTypeNameWithoutPackage(sn.Data)

	genericType := ""
	startGeneric := strings.Index(name, "[")
	if startGeneric != -1 && name[len(name)-1:] == "]" {
		genericType = collapseCommonPackages(name[startGeneric:])

		name = name[0:startGeneric]
	}

	i := strings.LastIndex(name, "Node")
	if i != -1 && i == len(name)-8 {
		name = name[0 : len(name)-8]
	} else {
		i = strings.LastIndex(name, "Node")
		if i != -1 && i == len(name)-4 {
			name = name[0 : len(name)-4]
		}
	}

	return utils.CamelCaseToSpaceCase(name) + genericType
}

func (sn Struct[T]) Description() string {
	if described, ok := any(sn.Data).(Describable); ok {
		return described.Description()
	}
	return ""
}

func (sn Struct[T]) Keywords() []string {
	if keyworded, ok := any(sn.Data).(Keyworded); ok {
		return keyworded.Keywords()
	}
	return nil
}

func (sn Struct[T]) Type() string {
	return refutil.GetTypeNameWithoutPackage(sn.Data)
}

func (sn Struct[T]) Path() string {
	packagePath := refutil.GetPackagePath(sn.Data)
	if !strings.Contains(packagePath, "/") {
		return packagePath
	}

	path := strings.Split(packagePath, "/")
	path = path[1:]
	if path[0] == "EliCDavis" {
		path = path[1:]
	}

	if path[0] == "polyform" {
		path = path[1:]
	}
	return strings.Join(path, "/")
}
