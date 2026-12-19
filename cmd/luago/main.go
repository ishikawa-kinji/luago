package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	goruntime "runtime"
	"strings"

	"luago/internal/runtime"
)

func main() {
	initDPIAwareness()
	os.Exit(run(os.Args))
}

func run(argv []string) int {
	if bundle, err := openSelfBundle(); err != nil {
		fmt.Fprintln(os.Stderr, "bundle error:", err)
		return 1
	} else if bundle != nil {
		defer bundle.Close()
		return runBundle(bundle, argv)
	}

	exeName := "luago"
	var rawArgs []string
	if len(argv) > 0 {
		exeName = argv[0]
		rawArgs = argv[1:]
	}

	if len(rawArgs) > 0 && rawArgs[0] == "build" {
		return runBuildCommand(exeName, rawArgs[1:])
	}

	fs := flag.NewFlagSet("luago", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	evalCode := fs.String("e", "", "Execute Lua code string")
	showVersion := fs.Bool("v", false, "Print version information and exit")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage:\n  %s [options] [script.lua [args...]]\n  %s build [options] <entry.lua>\n\nOptions:\n", exeName, exeName)
		fs.PrintDefaults()
	}

	if err := fs.Parse(rawArgs); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	if *showVersion {
		fmt.Printf("LuaGo %s (gopher-lua / %s %s/%s)\n",
			runtime.Version, goruntime.Version(), goruntime.GOOS, goruntime.GOARCH)
		return 0
	}

	args := fs.Args()

	rt := runtime.New(runtime.Options{})
	defer rt.Close()

	hasEval := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "e" {
			hasEval = true
		}
	})

	if hasEval {
		scriptName := ""
		scriptArgs := args
		if len(args) > 0 {
			scriptName = args[0]
			scriptArgs = args[1:]
		}
		rt.SetArgs(exeName, scriptName, scriptArgs)

		if err := rt.DoString(*evalCode); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if scriptName != "" {
			if err := rt.DoFile(scriptName); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
		return 0
	}

	if len(args) > 0 {
		scriptName := args[0]
		rt.SetArgs(exeName, scriptName, args[1:])
		if err := rt.DoFile(scriptName); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}

	rt.SetArgs(exeName, "", nil)
	return runREPL(rt)
}

func runREPL(rt *runtime.Runtime) int {
	fmt.Printf("LuaGo %s — interactive REPL ('.exit' oder Strg+Z zum Beenden)\n", runtime.Version)

	scanner := bufio.NewScanner(os.Stdin)
	var buffer strings.Builder
	multiline := false

	for {
		if multiline {
			fmt.Print(".. ")
		} else {
			fmt.Print("luago> ")
		}

		if !scanner.Scan() {
			fmt.Println()
			break
		}

		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		if !multiline {
			if trimmed == ".exit" || trimmed == ".quit" {
				break
			}
			if trimmed == "" {
				continue
			}
			buffer.WriteString(line)
		} else {
			buffer.WriteByte('\n')
			buffer.WriteString(line)
		}

		results, incomplete, err := rt.EvalREPL(buffer.String())
		if incomplete {
			multiline = true
			continue
		}

		buffer.Reset()
		multiline = false

		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		if len(results) > 0 {
			fmt.Println(strings.Join(results, "\t"))
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "REPL read error:", err)
		return 1
	}
	return 0
}
