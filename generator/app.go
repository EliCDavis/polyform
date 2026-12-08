package generator

import (
	"archive/zip"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"time"

	"github.com/EliCDavis/polyform/generator/cast"
	"github.com/EliCDavis/polyform/generator/cli"
	"github.com/EliCDavis/polyform/generator/coverage"
	"github.com/EliCDavis/polyform/generator/edit"
	"github.com/EliCDavis/polyform/generator/graph"
	"github.com/EliCDavis/polyform/generator/lang"
	"github.com/EliCDavis/polyform/generator/manifest"
	"github.com/EliCDavis/polyform/generator/persistence"
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/generator/room"
	"github.com/EliCDavis/polyform/generator/run"
	"github.com/EliCDavis/polyform/generator/serialize"
	"github.com/EliCDavis/polyform/generator/variable"
)

// DefaultSweepWarnThreshold is the default Sweep warning threshold.
const DefaultSweepWarnThreshold = 1000

type App struct {
	Name                    string
	Version                 string
	Description             string
	Authors                 []persistence.Author
	VariableFactory         func(variableType string) (variable.Variable, error)
	NodeOutputSerialization *serialize.TypeSwitch[manifest.Entry]
	Casts                   *cast.Table

	Out   io.Writer
	Err   io.Writer
	Graph *graph.Instance
}

func (a *App) ApplySchema(jsonPayload []byte) error {
	a.initGraphInstance()
	return a.Graph.ApplyAppSchema(jsonPayload)
}

func (a *App) applyProfileToGraph(profile variable.Profile) error {
	a.initGraphInstance()
	return a.Graph.ApplyProfile(profile)
}

//go:embed cli.tmpl
var cliTemplate string

type appCLI struct {
	Name        string
	Version     string
	Description string
	Authors     []persistence.Author
	Commands    []*cli.Command
}

func (a *App) graphConfig() graph.Config {
	return graph.Config{
		TypeFactory:     registry.Types(),
		VariableFactory: a.VariableFactory,
		Casts:           a.Casts,
	}
}

func (a *App) initGraphInstance() {
	if a.Graph != nil {
		return
	}
	a.Graph = graph.New(a.graphConfig())
}

func isSource(path string) bool {
	return filepath.Ext(path) == ".pf"
}

func (a *App) buildSource(path string, warnings io.Writer) (*graph.Instance, error) {
	source, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	built, diagnostics, err := lang.Build(string(source), a.graphConfig(), lang.Options{Path: path})
	for _, diagnostic := range diagnostics {
		fmt.Fprintln(warnings, diagnostic)
	}
	return built, err
}

func (a *App) loadGraphFromDisk(config string, warnings io.Writer) error {
	if config == "" {
		return nil
	}
	if isSource(config) {
		built, err := a.buildSource(config, warnings)
		if err != nil {
			return err
		}
		a.Graph = built
		return nil
	}

	fileData, err := os.ReadFile(config)
	if err != nil {
		return err
	}
	return a.ApplySchema(fileData)
}

func (a *App) Run(args []string) error {
	os_setup(a)
	// a.initGraphInstance()

	graphFlagName := "graph"
	graphDescription := "graph or .pf source to load"
	requiredGraphFlag := &cli.StringFlag{
		Name:        graphFlagName,
		Description: graphDescription,
		Action: func(app cli.RunState, s string) error {
			if s == "" && a.Graph == nil {
				return fmt.Errorf("graph flag is not provided and app has no embedded graph")
			}
			return a.loadGraphFromDisk(s, app.Err)
		},
	}
	optionalGraphFlag := &cli.StringFlag{
		Name:        graphFlagName,
		Description: graphDescription,
		Action: func(r cli.RunState, s string) error {
			if s == "" {
				a.initGraphInstance()
				return nil
			}
			return a.loadGraphFromDisk(s, r.Err)
		},
	}

	profileFlagName := "profile"
	profileFlag := &cli.StringFlag{
		Name:        profileFlagName,
		Description: "profile to apply to graph",
		Action: func(app cli.RunState, profileData string) error {
			if profileData == "" {
				return nil
			}
			var profile variable.Profile
			err := json.Unmarshal([]byte(profileData), &profile)
			if err != nil {
				return fmt.Errorf("unable to interpret profile flags data: %w", err)
			}
			return a.applyProfileToGraph(profile)
		},
	}

	var commands []*cli.Command
	commands = []*cli.Command{
		{
			Name:        "New",
			Description: "Create a new graph",
			Aliases:     []string{"new"},
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:        "name",
					Value:       "Graph",
					Description: "name of the graph",
				},
				&cli.StringFlag{
					Name:        "version",
					Value:       "v0.0.1",
					Description: "version of the graph",
				},
				&cli.StringFlag{
					Name:        "description",
					Description: "description of the graph",
				},
				&cli.StringFlag{
					Name:        "author",
					Description: "author of the graph",
				},
				&cli.StringFlag{
					Name:        "out",
					Description: "Optional path to file to write content to",
				},
			},
			Run: func(state *cli.RunState) error {
				graph := persistence.App{
					Name:        state.String("name"),
					Version:     state.String("version"),
					Description: state.String("description"),
				}

				authorFlag := state.String("author")
				if authorFlag != "" {
					graph.Authors = append(graph.Authors, persistence.Author{Name: authorFlag})
				}

				data, err := json.MarshalIndent(graph, "", "\t")
				if err != nil {
					return err
				}

				var out io.Writer = state.Out
				outFlag := state.String("out")
				if outFlag != "" {
					f, err := os.Create(outFlag)
					if err != nil {
						return err
					}
					defer f.Close()
					out = f
				}
				_, err = out.Write(data)
				return err
			},
		},
		{
			Name:        "Compile",
			Description: "Compile .pf source into a graph",
			Aliases:     []string{"compile"},
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:        "source",
					Description: "path to the .pf file to compile",
					Required:    true,
				},
				&cli.StringFlag{
					Name:        "out",
					Description: "Optional path to file to write content to",
				},
			},
			Run: func(state *cli.RunState) error {
				compiled, err := a.buildSource(state.String("source"), state.Err)
				if err != nil {
					return err
				}
				data, err := compiled.EncodeToAppSchema()
				if err != nil {
					return err
				}
				if out := state.String("out"); out != "" {
					return os.WriteFile(out, data, 0o644)
				}
				_, err = state.Out.Write(data)
				return err
			},
		},
		{
			Name:        "Generate",
			Description: "Runs all producers the graph has defined and saves it to the file system",
			Aliases:     []string{"generate", "gen"},
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:        "folder",
					Value:       ".",
					Description: "folder to save generated contents to",
				},
				requiredGraphFlag,
				profileFlag,
			},
			Run: func(appState *cli.RunState) error {
				return graph.WriteToFolder(a.Graph, appState.String("folder"))
			},
		},
		{
			Name:        "Sweep",
			Description: "Runs the graph once per combination of a saved variant set's ranges, writing each to its own subfolder",
			Aliases:     []string{"sweep"},
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:        "set",
					Required:    true,
					Description: "name of the saved variant set to sweep",
				},
				&cli.StringFlag{
					Name:        "folder",
					Value:       ".",
					Description: "folder to save generated contents to",
				},
				&cli.BoolFlag{
					Name:        "confirm",
					Description: "required to proceed when the sweep would produce more than the warning threshold",
				},
				&cli.IntFlag{
					Name:        "warn-threshold",
					Value:       DefaultSweepWarnThreshold,
					Description: "combination count above which the sweep refuses to run without -confirm",
				},
				requiredGraphFlag,
				profileFlag,
			},
			Run: func(appState *cli.RunState) error {
				set, err := a.Graph.VariantSets().Get(appState.String("set"))
				if err != nil {
					return err
				}

				total := set.TotalCombinations()
				fmt.Fprintf(appState.Out, "This sweep will produce %d variants.\n", total)

				warnThreshold := appState.Int("warn-threshold")
				if total > warnThreshold && !appState.Bool("confirm") {
					return fmt.Errorf("sweep would produce %d variants, over the %d warning threshold - pass -confirm to proceed anyway, or narrow the variant set's ranges", total, warnThreshold)
				}

				profiles, err := set.Sweep()
				if err != nil {
					return err
				}

				return RunVariants(a.Graph, profiles, appState.String("folder"))
			},
		},
		{
			Name:        "Sample",
			Description: "Runs the graph against N random combinations of a saved variant set's ranges, writing each to its own subfolder",
			Aliases:     []string{"sample"},
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:        "set",
					Required:    true,
					Description: "name of the saved variant set to sample",
				},
				&cli.IntFlag{
					Name:        "count",
					Required:    true,
					Description: "how many random combinations to generate",
				},
				&cli.Int64Flag{
					Name:        "seed",
					Description: "random seed, for a reproducible sample - defaults to a random seed each run",
				},
				&cli.StringFlag{
					Name:        "folder",
					Value:       ".",
					Description: "folder to save generated contents to",
				},
				requiredGraphFlag,
				profileFlag,
			},
			Run: func(appState *cli.RunState) error {
				set, err := a.Graph.VariantSets().Get(appState.String("set"))
				if err != nil {
					return err
				}

				seed := appState.Int64("seed")
				if seed == 0 {
					seed = time.Now().UnixNano()
				}
				fmt.Fprintf(appState.Out, "Sampling with seed %d.\n", seed)

				profiles, err := set.Sample(appState.Int("count"), rand.New(rand.NewSource(seed)))
				if err != nil {
					return err
				}

				return RunVariants(a.Graph, profiles, appState.String("folder"))
			},
		},
		{
			Name:        "Edit",
			Description: "Starts an http server and hosts a webplayer for editing the execution graph",
			Aliases:     []string{"edit"},
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:        "host",
					Value:       "localhost",
					Description: "interface to bind to",
				},
				&cli.StringFlag{
					Name:        "port",
					Value:       "8080",
					Description: "port to serve over",
				},
				&cli.BoolFlag{
					Name:        "autosave",
					Description: "Whether or not to save changes back to the loaded graph",
				},
				&cli.BoolFlag{
					Name:        "launch-browser",
					Description: "Whether or not to open the web page in the web browser",
					Value:       true,
				},
				&cli.BoolFlag{
					Name:        "ssl",
					Description: "Whether or not to use SSL",
				},
				&cli.StringFlag{
					Name:        "ssl.cert",
					Value:       "cert.pem",
					Description: "Path to cert file",
				},
				&cli.StringFlag{
					Name:        "ssl.key",
					Value:       "key.pem",
					Description: "Path to key file",
				},
				&cli.BoolFlag{
					Name:        "xr",
					Description: "Whether or not to offer entering VR",
					Value:       true,
				},
				&cli.DurationFlag{
					Name:        "ping-period",
					Value:       time.Second * 54,
					Description: "Send pings to peer with this period over websocketed connection. Must be less than pongWait",
				},
				&cli.DurationFlag{
					Name:        "pong-wait",
					Value:       time.Second * 60,
					Description: "Time allowed to read the next pong message from the peer over a websocketed connection",
				},
				&cli.DurationFlag{
					Name:        "write-wait",
					Value:       time.Second * 10,
					Description: "Time allowed to write a message to the peer over a websocketed connection",
				},
				&cli.Int64Flag{
					Name:        "max-message-size",
					Value:       1024 * 2,
					Description: "Maximum message size allowed from peer over websocketed connection",
				},
				optionalGraphFlag,
			},
			Run: func(appState *cli.RunState) error {
				if path := appState.String(graphFlagName); appState.Bool("autosave") && isSource(path) {
					return fmt.Errorf("autosave would overwrite %s with a graph; compile it and edit the result", path)
				}
				webScene := room.DefaultWebScene()
				webScene.XrEnabled = appState.Bool("xr")

				server := edit.Server{
					Webscene:                webScene,
					Graph:                   a.Graph,
					Host:                    appState.String("host"),
					Port:                    appState.String("port"),
					LaunchWebbrowser:        appState.Bool("launch-browser"),
					VariableFactory:         a.VariableFactory,
					NodeOutputSerialization: a.NodeOutputSerialization,

					Autosave:   appState.Bool("autosave"),
					ConfigPath: appState.String(graphFlagName),

					Tls:      appState.Bool("ssl"),
					CertPath: appState.String("ssl.cert"),
					KeyPath:  appState.String("ssl.key"),

					ClientConfig: &room.ClientConfig{
						MaxMessageSize: appState.Int64("max-message-size"),
						PingPeriod:     appState.Duration("ping-period"),
						PongWait:       appState.Duration("pong-wait"),
						WriteWait:      appState.Duration("write-wait"),
					},
				}
				return server.Serve()
			},
		},
		{
			Name:        "Serve",
			Aliases:     []string{"serve"},
			Description: "Starts a 'production' server meant for taking requests for executing a certain graph",
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:        "host",
					Value:       "localhost",
					Description: "interface to bind to",
				},
				&cli.StringFlag{
					Name:        "port",
					Value:       "8080",
					Description: "port to serve over",
				},
				&cli.BoolFlag{
					Name:        "ssl",
					Description: "Whether or not to use SSL",
				},
				&cli.StringFlag{
					Name:        "ssl.cert",
					Value:       "cert.pem",
					Description: "Path to cert file",
				},
				&cli.StringFlag{
					Name:        "ssl.key",
					Value:       "key.pem",
					Description: "Path to key file",
				},
				&cli.IntFlag{
					Name:        "cache-size",
					Value:       100,
					Description: "Path to key file",
				},
				requiredGraphFlag,
				profileFlag,
			},
			Run: func(appState *cli.RunState) error {
				server := run.Server{
					Graph: a.Graph,
					Host:  appState.String("host"),
					Port:  appState.String("port"),

					Tls:       appState.Bool("ssl"),
					CertPath:  appState.String("ssl.cert"),
					KeyPath:   appState.String("ssl.key"),
					CacheSize: appState.Int("cache-size"),
				}
				return server.Serve()
			},
		},
		{
			Name:        "Zip",
			Description: "Runs all producers defined and writes it to a zip file",
			Aliases:     []string{"zip", "z"},
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:        "out",
					Description: "file to write the contents of the zip too",
				},
				requiredGraphFlag,
				profileFlag,
			},
			Run: func(appState *cli.RunState) error {

				fileFlag := appState.String("out")

				var out io.Writer = appState.Out
				if fileFlag != "" {
					f, err := os.Create(fileFlag)
					if err != nil {
						return err
					}
					defer f.Close()
					out = f
				}

				z := zip.NewWriter(out)
				if err := graph.WriteToZip(a.Graph, z); err != nil {
					return err
				}

				return z.Close()
			},
		},
		{
			Name:        "Mermaid",
			Description: "Create a mermaid flow chart for a specific producer",
			Aliases:     []string{"mermaid"},
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:        "out",
					Description: "Optional path to file to write content to",
				},
				requiredGraphFlag,
			},
			Run: func(appState *cli.RunState) error {
				var out io.Writer = os.Stdout
				fileFlag := appState.String("out")
				if fileFlag != "" {
					f, err := os.Create(fileFlag)
					if err != nil {
						return err
					}
					defer f.Close()
					out = f
				}

				return graph.WriteMermaid(a.Graph, out)
			},
		},
		{
			Name:        "Documentation",
			Description: "Create a document describing all available nodes",
			Aliases:     []string{"documentation", "docs"},
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:        "out",
					Description: "Optional path to file to write content to",
				},
				&cli.StringFlag{
					Name:        "format",
					Value:       "markdown",
					Description: "How to write documentation [markdown, html]",
				},
				optionalGraphFlag,
			},
			Run: func(appState *cli.RunState) error {
				format := strings.ToLower(strings.TrimSpace(appState.String("format")))
				if format != "html" && format != "markdown" {
					return fmt.Errorf("unrecognized format %q", format)
				}

				var out io.Writer = os.Stdout

				fileFlag := appState.String("out")
				if fileFlag != "" {
					f, err := os.Create(fileFlag)
					if err != nil {
						return err
					}
					defer f.Close()
					out = f
				}

				details := a.Graph.Details()
				name, description, version := details.Name, details.Description, details.Version
				if name == "" {
					name = a.Name
					description = a.Description
					version = a.Version
				}
				doc := DocumentationWriter{
					Title:       name,
					Description: description,
					Version:     version,
					NodeTypes:   registry.Types(),
				}

				switch format {
				case "markdown":
					return doc.WriteSingleMarkdown(out)

				case "html":
					return doc.WriteSingleHTML(out)
				}
				return nil
			},
		},
		{
			Name:        "Swagger",
			Description: "Create a swagger 2.0 file",
			Aliases:     []string{"swagger"},
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:        "out",
					Description: "Optional path to file to write content to",
				},
				requiredGraphFlag,
			},
			Run: func(appState *cli.RunState) error {
				var out io.Writer = appState.Out
				fileFlag := appState.String("out")
				if fileFlag != "" {
					f, err := os.Create(fileFlag)
					if err != nil {
						return err
					}
					defer f.Close()
					out = f
				}

				return graph.WriteSwagger(a.Graph, out)
			},
		},
		{
			Name:        "Outline",
			Description: "outline the data embedded in a graph",
			Aliases:     []string{"outline"},
			Flags: []cli.Flag{
				requiredGraphFlag,
			},
			Run: func(app *cli.RunState) error {
				return graph.WriteOutline(a.Graph, app.Out)
			},
		},
		{
			Name:        "Coverage",
			Description: "Report which registered node types the graphs under a folder use",
			Aliases:     []string{"coverage"},
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:        "folder",
					Description: "Folder searched recursively for graph files",
					Required:    true,
				},
				&cli.StringFlag{
					Name:        "baseline",
					Description: "Optional folder of graphs already covered; ranks folder's graphs by the types they add",
				},
			},
			Run: func(appState *cli.RunState) error {
				report, err := coverage.Scan(registry.Types(), appState.String("folder"))
				if err != nil {
					return err
				}

				baselineFolder := appState.String("baseline")
				if baselineFolder == "" {
					return report.WriteMarkdown(appState.Out)
				}

				baseline, err := coverage.Scan(registry.Types(), baselineFolder)
				if err != nil {
					return err
				}
				if err := baseline.WriteMarkdown(appState.Out); err != nil {
					return err
				}
				covered := baseline.Used()
				return coverage.WriteAdditionsMarkdown(appState.Out, len(covered), len(baseline.Usage), report.RankAdditions(covered, 10))
			},
		},
		{
			Name:        "Help",
			Description: "",
			Aliases:     []string{"help", "h"},
			Run: func(appState *cli.RunState) error {
				cliDetails := appCLI{
					Name:        a.Name,
					Version:     a.Version,
					Authors:     a.Authors,
					Description: a.Description,
					Commands:    commands,
				}

				tmpl, err := template.New("CLI App").Parse(cliTemplate)
				if err != nil {
					return err
				}
				return tmpl.Execute(appState.Out, cliDetails)
			},
		},
	}

	cliApp := cli.App{
		Commands: commands,
		Out:      a.Out,
		Err:      a.Err,
	}

	if isWasm() {
		return cliApp.Run([]string{".", "edit"})
	}

	return cliApp.Run(args)
}
