# .pf source

A `.pf` file declares one polyform graph. It is compiled whole: order does not matter, nothing runs top to bottom, and a file with any error changes nothing. Edit the file, then call `build_source` with its path.

Every registered node can be called. The operators and math functions below are shorthand for a few of them, not the whole catalog. Before writing something out by hand or deciding it does not exist, search by what it does: `source_signatures` with a `query` such as `"vector length"` or `"remainder"`, then pass the names it finds back as `names` to read their signatures.

## Bindings and nodes

```pf
sphere := primitives.UvSphere(Radius: 1.5, Rows: 12)
flat := meshops.FlatNormals(Mesh: sphere)
```

- `name := value` declares a binding. The name is the node's id in the graph and in every other tool.
- `Variable`, `VariableGroup`, `Profile`, `VariantSet`, `Range`, `Discrete`, `Producer`, `graph`, `enum`, `import`, `foreach`, `each`, `true`, `false`, `pi` and `none` are reserved and cannot name a binding, graph, enum or parameter. A graph cannot take the name of a math function below.
- A node call names every argument: `Port: value`, commas between, a trailing comma optional, newlines allowed. Order is free.
- An omitted input takes its default.
- Node names are the Go type without its `Node` suffix, in its exact case: `primitives.UvSphere`. Generic types spell their type argument: `parameter.Value[float64](...)`.
- Port names drop their spaces: the port `Metallic Factor` is written `MetallicFactor`.
- A bare reference reads the `Out` port, or a node's only output: `Mesh: sphere`. Name any other output: `Mesh: split.Front`.
- `.Field` on a value reads it through the value type's `Select` node: `box.Size.X`, `place.Position.Y`, `Offset.Z` on a parameter. A list reads the field of each element.
- `list[i]` reads one element; a negative index counts back from the end. An enum value indexes by its member's position: `heights[Kind]`.
- `[a, b, c][i]` and `parts[i]` on a bound list of nodes build only the element picked.
- A list of ints gathers, one element per index: `points[[0, 2, 2]]`. A list of bools keeps the elements where it is true: `xs[xs > 0.5]`.
- `list[i:j]` takes elements `i` up to `j`; either end may be left out, and negative ends count back: `path[1:]`, `path[:-1]`.
- `x := split.Front` names the `split` node's output; `x := meshops.Split(...).Front` and `x := a + b` name the node they create.
- A call can sit inside an argument: `Mesh: primitives.UvSphere(Radius: 1)`. Such a node gets an id like `Anon-Node-3`.
- One output can feed any number of inputs.
- A binding that does not lead to a producer creates no node and is reported as a warning.
- An input that takes several wires gets a list: `Models: [a, b]`. To feed a list value into it, spread it: `Meshes: [arrays.Spread(Array: parts)]`.

## Values

| Write | Type |
| --- | --- |
| `1` | int |
| `1.0`, `2e3` | float64 |
| `"text"` | string |
| `true`, `false` | bool |
| `#rrggbb`, `#rrggbbaa` | color |
| `(x, y)`, `(x, y, z)`, `(x, y, z, w)` | vector2, vector3, vector4 or quaternion, by the port |
| `[a, b, c]` | list |
| `Enum.Member`, `pkg.Enum.Member` | enum member; a member's spaces are dropped: `Font.SansBold` |

- A value written into an argument is stored on that port. A value bound to a name, `radius := 1.0`, becomes a parameter node that any number of inputs can share.
- A bound value's type follows the ports it feeds when they agree; otherwise it is the type of the literal.
- `+ - * /` and unary `-` compile to math nodes, picked by the operand types: numbers, vectors, and a vector scaled or divided by a number. `%` is the remainder of two numbers, with the divisor's sign. A list operand applies the operator to each element. Constant expressions fold to a value. `(a)` groups; `(a, b)` is a tuple. Negate directly: `(-d.Z, 0.0, d.X)`.
- `< <= > >= == !=` compare two numbers into a bool; `&& || !` combine bools. `==` and `!=` also compare an enum value with a member, `Style == RoofStyle.Conical`, and two strings. Precedence follows Go: `* / %`, then `+ -`, then comparisons, then `&&`, then `||`. These also apply per element to lists.
- `c ? a : b` is `a` when `c` is true, else `b`, and builds only that branch. A list of bools picks per element; a single-value branch applies to every element. `c ? part : none` leaves the part out when `c` is false, as in `Children: [base, ShowLabels ? labels : none]`.
- `min(a, b, ...)`, `max(...)`, `clamp(x, lo, hi)`, `round(x)`, `floor(x)`, `ceil(x)`, `abs(x)` and `sqrt(x)` take numbers and read whichever output the use needs, so `Samples: round(n)` gets an int. `min(list)` and `max(list)` reduce a list to one value. `pi` is π.
- `length(v)`, `normalize(v)`, `dot(a, b)` and `distance(a, b)` take 2D or 3D vectors.
- Rotations are quaternions; build them from an angle rather than typing the four components: `quaternion.FromTheta(Theta: pi / 2.0, Direction: (0.0, 1.0, 0.0))`.
- Tuples and lists may hold any expression: `(0.0, h, 0.0)`, `[(x, 0.0), (x, w)]`. One that is not constant compiles to a vector node or `arrays.FromElements`.
- Types nest lists: `[][]vector2.Vector[float64]`.
- Mismatched types go through the registered casts, such as int to float64.

## Graphs

```pf
// The description of the graph.
graph Part(Size float64 = 1.0, Mat gltf.PolyformMaterial) (Out gltf.PolyformModel) {
	shape := primitives.Cube(Width: Size, Height: Size, Depth: Size)
	Out = gltf.Model(Mesh: shape, Material: Mat)
}

part := Part(Mat: gltf.Material(Color: #808080))
```

- `graph Name(params) (results) { body }` declares a subgraph. Declarations sit at the top level only; graphs call each other freely but not themselves.
- A parameter is `Name type`, with an optional `= default`. A parameter a call leaves out takes its default, or its type's zero value when it has none.
- Each result is assigned once in the body with `Result = value`. The body reads it by name like a binding. Calls read results like node outputs; a result named `Out` reads bare.
- Types are written as the ports report them: `float64`, `int`, `bool`, `string`, `vector3.Vector[float64]`, `coloring.Color`, `modeling.Mesh`, `gltf.PolyformModel`, `[]float64`, or a declared enum name.
- A graph body sees its parameters, its own bindings and every top-level constant, such as `up := (0.0, 1.0, 0.0)`, `oak := #8a5a32` or `padY := (padH - sink) / 2.0`; each graph that reads one gets its own copy. A parameter default may name a constant: `Colour coloring.Color = oak`. A graph may read a variable, with a warning; everything else comes in as a parameter.
- A comment directly above a graph, enum or bound value becomes its description.

### For Each

```pf
graph Piece(Offset each vector3.Vector[float64]) (Out modeling.Mesh) {
	Out = meshops.TranslateAttribute3D(Mesh: primitives.Cube(), Amount: Offset)
}

pieces := foreach Piece(Offset: [(0, 0, 0), (2, 0, 0)])
```

- `foreach Name(...)` runs the graph once per element. Parameters marked `each` take a list and receive one element per run; others are shared by every run. Every result becomes a list.

## Enums

```pf
enum Style { Round, Square }

graph Tip(Kind Style = Style.Round) (Out Style) {
	Out = Kind
}

order := [Style.Square, Style.Round]
every := enum.Members[Style]()
font := extrude.Font.Mono
```

- Members write as values anywhere: bound to a name, in lists, as the branches of `?:`. `enum.Members[Style]()` lists every member in order, for `foreach` or indexing.

## Variables, profiles and variant sets

```pf
size := Variable(Name: "Size", Description: "Edge length", Value: 1.0)
count := Variable(Name: "Count", Value: 4)
shape := VariableGroup(Name: "Shape", Variables: [size, count])

large := Profile(Name: "Large", Values: {size: 3.0, count: 8}, Default: true)
sweep := VariantSet(Name: "Sweep", Dimensions: [
	Range(Variable: size, Min: 0.5, Max: 2.0, Samples: 4),
	Discrete(Variable: count, Values: [2, 4, 8]),
])
```

- A variable's type comes from its `Value`. Its name holds no `/`; groups nest variables and other groups, and a variable sits in at most one group.
- Other tools address a grouped variable by its path: `Shape/Size`.
- Profile `Values` map variables to values. The `Default: true` profile sets the variables' starting values.

## Producers

```pf
manifest := gltf.Manifest(Models: [part])
out := Producer(Name: "part", Manifest: manifest)
```

`Producer` names an output that `generate` writes and the rest of the graph is built toward. A procedural texture is written as an image with `texturing.PNG(Texture: grain, Name: "grain.png")`; feed the texture to materials directly rather than through a file.

## Files

```pf
// Name: Title of the graph
// Description: What the graph makes
// Version: 0.1.0

import "./parts.pf"

//pf:embed textures/stone.png
stone := parameter.Image()
```

- `Key: value` comments at the top of the file, followed by a blank line, set the graph's name, description and version.
- `import` brings another file's graphs, enums and constants into scope by their own names; its other bindings are ignored. Paths are relative to the importing file.
- `//pf:embed path` above a `parameter.File()` or `parameter.Image()` binding loads that file into it. It is for images that cannot be generated, such as photos and scans.
