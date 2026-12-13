package mcp

import (
	"fmt"
	"math"
	"reflect"
	"strings"

	"github.com/EliCDavis/polyform/formats/gltf"
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/trs"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector2"
	"github.com/EliCDavis/vector/vector3"
	"github.com/EliCDavis/vector/vector4"
)

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func finiteOr(v, fallback float64) float64 {
	if isFinite(v) {
		return v
	}
	return fallback
}

func finiteVector3(v vector3.Float64, fallback float64) vector3.Float64 {
	return vector3.New(finiteOr(v.X(), fallback), finiteOr(v.Y(), fallback), finiteOr(v.Z(), fallback))
}

func vector3Finite(v vector3.Float64) bool {
	return isFinite(v.X()) && isFinite(v.Y()) && isFinite(v.Z())
}

func trsFinite(t trs.TRS) bool {
	r := t.Rotation()
	return vector3Finite(t.Position()) && vector3Finite(t.Scale()) && vector3Finite(r.Dir()) && isFinite(r.W())
}

func finiteTRS(t trs.TRS) trs.TRS {
	rotation := t.Rotation()
	if !vector3Finite(rotation.Dir()) || !isFinite(rotation.W()) {
		rotation = quaternion.Identity()
	}
	return trs.New(finiteVector3(t.Position(), 0), rotation, finiteVector3(t.Scale(), 1))
}

// Untouched models keep their pointers: the glTF writer shares meshes and materials by pointer.
func finiteScene(scene gltf.PolyformScene) (gltf.PolyformScene, []string) {
	var warnings []string
	models := make([]*gltf.PolyformModel, len(scene.Models))
	for i, model := range scene.Models {
		models[i] = finiteModel(model, "", &warnings)
	}
	scene.Models = models
	return scene, warnings
}

func finiteModel(model *gltf.PolyformModel, parent string, warnings *[]string) *gltf.PolyformModel {
	if model == nil {
		return nil
	}
	path := model.Name
	if parent != "" {
		path = parent + "/" + model.Name
	}

	var where []string
	copied := *model
	if model.TRS != nil && !trsFinite(*model.TRS) {
		fixed := finiteTRS(*model.TRS)
		copied.TRS = &fixed
		where = append(where, "its transform")
	}
	if bad := countNonFiniteTRS(model.GpuInstances); bad > 0 {
		copied.GpuInstances = make([]trs.TRS, len(model.GpuInstances))
		for i, instance := range model.GpuInstances {
			copied.GpuInstances[i] = finiteTRS(instance)
		}
		where = append(where, fmt.Sprintf("%d of %d GPU instances", bad, len(model.GpuInstances)))
	}
	if model.Mesh != nil {
		if fixed, attributes := finiteMesh(*model.Mesh); len(attributes) > 0 {
			copied.Mesh = &fixed
			where = append(where, "mesh attribute "+strings.Join(attributes, ", "))
		}
	}
	if len(where) > 0 {
		*warnings = append(*warnings, fmt.Sprintf("%s: NaN or infinite values in %s; zeroed here (rotations reset, scales set to 1), and generate fails until the node producing them is fixed", path, strings.Join(where, " and ")))
	}

	changed := len(where) > 0
	if len(model.Children) > 0 {
		children := make([]*gltf.PolyformModel, len(model.Children))
		for i, child := range model.Children {
			children[i] = finiteModel(child, path, warnings)
			changed = changed || children[i] != child
		}
		copied.Children = children
	}
	if !changed {
		return model
	}
	return &copied
}

func countNonFiniteTRS(transforms []trs.TRS) int {
	bad := 0
	for _, t := range transforms {
		if !trsFinite(t) {
			bad++
		}
	}
	return bad
}

func finiteMesh(mesh modeling.Mesh) (modeling.Mesh, []string) {
	var attributes []string
	for _, attr := range mesh.Float4Attributes() {
		data := mesh.Float4Attribute(attr)
		values := make([]vector4.Float64, data.Len())
		bad := false
		for i := range values {
			v := data.At(i)
			values[i] = vector4.New(finiteOr(v.X(), 0), finiteOr(v.Y(), 0), finiteOr(v.Z(), 0), finiteOr(v.W(), 0))
			bad = bad || values[i] != v
		}
		if bad {
			mesh = mesh.SetFloat4Attribute(attr, values)
			attributes = append(attributes, attr)
		}
	}
	for _, attr := range mesh.Float3Attributes() {
		data := mesh.Float3Attribute(attr)
		values := make([]vector3.Float64, data.Len())
		bad := false
		for i := range values {
			v := data.At(i)
			values[i] = finiteVector3(v, 0)
			bad = bad || !vector3Finite(v)
		}
		if bad {
			mesh = mesh.SetFloat3Attribute(attr, values)
			attributes = append(attributes, attr)
		}
	}
	for _, attr := range mesh.Float2Attributes() {
		data := mesh.Float2Attribute(attr)
		values := make([]vector2.Float64, data.Len())
		bad := false
		for i := range values {
			v := data.At(i)
			values[i] = vector2.New(finiteOr(v.X(), 0), finiteOr(v.Y(), 0))
			bad = bad || !isFinite(v.X()) || !isFinite(v.Y())
		}
		if bad {
			mesh = mesh.SetFloat2Attribute(attr, values)
			attributes = append(attributes, attr)
		}
	}
	for _, attr := range mesh.Float1Attributes() {
		data := mesh.Float1Attribute(attr)
		values := make([]float64, data.Len())
		bad := false
		for i := range values {
			values[i] = finiteOr(data.At(i), 0)
			bad = bad || !isFinite(data.At(i))
		}
		if bad {
			mesh = mesh.SetFloat1Attribute(attr, values)
			attributes = append(attributes, attr)
		}
	}
	return mesh, attributes
}

func finiteJSON(ptr any) []string {
	var paths []string
	scrubValue(reflect.ValueOf(ptr), "", &paths)
	return paths
}

func scrubValue(v reflect.Value, path string, paths *[]string) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return
		}
		if v.Kind() == reflect.Interface {
			inner := v.Elem()
			if inner.Kind() == reflect.Float64 || inner.Kind() == reflect.Float32 {
				if !isFinite(inner.Float()) && v.CanSet() {
					v.Set(reflect.Zero(inner.Type()))
					*paths = append(*paths, path)
				}
				return
			}
		}
		scrubValue(v.Elem(), path, paths)
	case reflect.Float32, reflect.Float64:
		if !isFinite(v.Float()) && v.CanSet() {
			v.SetFloat(0)
			*paths = append(*paths, path)
		}
	case reflect.Struct:
		t := v.Type()
		for i := range v.NumField() {
			field := t.Field(i)
			if !field.IsExported() {
				continue
			}
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "-" {
				continue
			}
			if name == "" {
				name = field.Name
			}
			scrubValue(v.Field(i), joinPath(path, name), paths)
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			scrubValue(v.Index(i), fmt.Sprintf("%s[%d]", path, i), paths)
		}
	case reflect.Map:
		for _, key := range v.MapKeys() {
			entry := reflect.New(v.Type().Elem()).Elem()
			entry.Set(v.MapIndex(key))
			before := len(*paths)
			scrubValue(entry, joinPath(path, fmt.Sprint(key.Interface())), paths)
			if len(*paths) > before {
				v.SetMapIndex(key, entry)
			}
		}
	}
}

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

func nonFiniteWarning(paths []string) string {
	const shown = 8
	listed := paths
	more := ""
	if len(paths) > shown {
		listed = paths[:shown]
		more = fmt.Sprintf(" and %d more", len(paths)-shown)
	}
	return fmt.Sprintf("NaN or infinite values were reported as 0 at %s%s", strings.Join(listed, ", "), more)
}
