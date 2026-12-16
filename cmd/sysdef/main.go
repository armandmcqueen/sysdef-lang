// sysdef is the toolchain for the sysdef language: one binary, one subcommand per tool.
package main

import (
	"flag"
	"fmt"
	sysdeflang "github.com/armandmcqueen/sysdef-lang"
	"os"
	"sort"
	"strings"

	"github.com/armandmcqueen/sysdef-lang/internal/maps"
	"github.com/armandmcqueen/sysdef-lang/internal/model"
	"github.com/armandmcqueen/sysdef-lang/internal/spine"
)

const usage = `sysdef: tools for the sysdef language

  sysdef check <folder>          validate field names, names and references
  sysdef agent <command>         for coding agents: the structure as plain text. Start with
                                 "sysdef agent skill"; "sysdef agent help" lists the rest
  sysdef spine <folder>          read the sysdef in a browser: the HL as one document,
                                 each part opening its FSL in place
      --port N                   listen on this port (default: any free port)
      --no-open                  do not open the browser
  sysdef spine skill             print the instructions an agent follows to write the
                                 requirement links the reader shows (a SKILL.md)
  sysdef spine links <folder>    run a coding agent to write those links
      --agent claude|codex       which agent to run (default: claude)
      --model NAME               model for the agent (default: the agent's own)
  sysdef spine links check <folder>
                                 verify every link's quote against the sysdef
  sysdef maps <folder>           pictures of the structure in a browser: which unit owns
                                 which and how they connect, one layer at a time (the
                                 intent in the HL, or the implementation in the FSL).
                                 Two plain views and a set of experimental ones.
      --port N, --no-open        as for spine
  sysdef version

<folder> holds the hl/ and fsl/ trees. The links file is <folder>/.sysdef/spine/links.json.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "check":
		err = check(os.Args[2:])
	case "spine":
		err = spineCmd(os.Args[2:])
	case "maps":
		err = mapsCmd(os.Args[2:])
	case "agent":
		err = agentCmd(os.Args[2:])
	case "version", "--version":
		fmt.Println(sysdeflang.Version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "sysdef:", err)
		os.Exit(1)
	}
}

// parse accepts flags before or after the folder, and requires exactly one folder.
func parse(fs *flag.FlagSet, args []string) (string, error) {
	var rest []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return "", err
		}
		if fs.NArg() == 0 {
			break
		}
		rest = append(rest, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(rest) != 1 {
		return "", fmt.Errorf("expected one folder, the one holding hl/ and fsl/")
	}
	return rest[0], nil
}

func check(args []string) error {
	root, err := parse(flag.NewFlagSet("check", flag.ExitOnError), args)
	if err != nil {
		return err
	}
	m, err := model.Load(root)
	if err != nil {
		return err
	}
	fmt.Printf("%d files, %d names, %d references\n", m.Meta.Files, m.Meta.Names, m.Meta.References)
	for _, layer := range model.Layers {
		k := m.Meta.Kinds[layer]
		if k == nil {
			continue
		}
		var parts []string
		for _, kind := range []string{"unit", "actor", "must", "must_not", "behavior", "data", "config"} {
			if k[kind] > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", k[kind], kind))
			}
		}
		fmt.Printf("  %-3s  %s, %d words\n", layer, strings.Join(parts, ", "), m.Meta.Words[layer])
	}
	for _, f := range m.Meta.Findings {
		fmt.Println("note:", f)
	}
	if len(m.Meta.Problems) == 0 {
		fmt.Println("no problems")
		return nil
	}
	sort.Strings(m.Meta.Problems)
	for _, p := range m.Meta.Problems {
		fmt.Println("problem:", p)
	}
	return fmt.Errorf("%d problems", len(m.Meta.Problems))
}

func spineCmd(args []string) error {
	if len(args) > 0 && args[0] == "skill" {
		fmt.Print(spine.Skill)
		return nil
	}
	if len(args) > 0 && args[0] == "links" {
		if len(args) > 1 && args[1] == "check" {
			root, err := parse(flag.NewFlagSet("spine links check", flag.ExitOnError), args[2:])
			if err != nil {
				return err
			}
			return linksCheck(root)
		}
		fs := flag.NewFlagSet("spine links", flag.ExitOnError)
		agent := fs.String("agent", "claude", "coding agent to run: claude or codex")
		modelName := fs.String("model", "", "model for the agent")
		root, err := parse(fs, args[1:])
		if err != nil {
			return err
		}
		if _, err := model.Load(root); err != nil {
			return err
		}
		if err := spine.RunAgent(*agent, root, *modelName); err != nil {
			return err
		}
		fmt.Println()
		return linksCheck(root)
	}
	fs := flag.NewFlagSet("spine", flag.ExitOnError)
	port := fs.Int("port", 0, "port to listen on (0: any free port)")
	noOpen := fs.Bool("no-open", false, "do not open the browser")
	root, err := parse(fs, args)
	if err != nil {
		return err
	}
	return spine.Serve(root, *port, !*noOpen)
}

func mapsCmd(args []string) error {
	fs := flag.NewFlagSet("maps", flag.ExitOnError)
	port := fs.Int("port", 0, "port to listen on (0: any free port)")
	noOpen := fs.Bool("no-open", false, "do not open the browser")
	root, err := parse(fs, args)
	if err != nil {
		return err
	}
	return spine.ServeHandler(maps.Handler(root), root, *port, !*noOpen)
}

// linksCheck reports what the reader will and will not show from the links file.
func linksCheck(root string) error {
	m, err := model.Load(root)
	if err != nil {
		return err
	}
	l, err := spine.ReadLinks(root)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("no links file at %s", spine.LinksPath(root))
		}
		return err
	}
	rep := spine.Check(m, l)
	fmt.Printf("%d of %d HL requirements have an item\n", rep.Requested-len(rep.Missing), rep.Requested)
	fmt.Printf("%d of %d links pass\n", rep.Cites-len(rep.Failures), rep.Cites)
	for _, f := range rep.Failures {
		step := ""
		if f.Cite.Step != "" {
			step = " step " + string(f.Cite.Step)
		}
		fmt.Printf("failing link: %s %s -> %s%s: %s\n    %q\n", f.Req, f.List, f.Cite.FQN, step, f.Why, f.Cite.Quote)
	}
	for _, r := range rep.BadItems {
		fmt.Printf("bad item: %q is not an HL requirement, or is listed twice\n", r)
	}
	for _, r := range rep.Missing {
		fmt.Println("no item:", r)
	}
	if n := len(rep.Failures) + len(rep.BadItems); n > 0 {
		return fmt.Errorf("%d links or items the reader will not show", n)
	}
	return nil
}
