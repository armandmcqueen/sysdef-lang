package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/armandmcqueen/sysdef-lang/internal/model"
	"github.com/armandmcqueen/sysdef-lang/internal/structure"
)

const agentUsage = `sysdef agent: the structure of a sysdef as plain text, for a coding agent

  sysdef agent skill                   print the instructions for using these (a SKILL.md)
  sysdef agent tree <folder> [name]    every unit, one line each: parts, connections, summary
      --layer hl|fsl                   the intent (default) or the implementation
      --depth N                        how many levels to show
  sysdef agent show <folder> <name>    everything about one unit, requirement, behavior or entry
  sysdef agent find <folder> <text>    every name and sentence holding the text
  sysdef agent rules <folder> [name]   every requirement, in full, of the system or of one unit
      --must-not                       only the things that must never happen
  sysdef agent links <folder> [name] [name]
                                       connections between the parts of the system or of one
                                       unit; with two names, the sentences that connect them
      --layer hl|fsl, --min N          which layer; only links with at least N references
  sysdef agent flow <folder> <name>    one behavior, step by step, and the behaviors it names
      --depth N                        how many behaviors deep to follow (default: 3)

show, find, rules and flow cover both layers unless --layer hl|fsl is given.
`

// agentCmd holds every command whose reader is an agent.
func agentCmd(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, agentUsage)
		os.Exit(2)
	}
	switch args[0] {
	case "skill":
		fmt.Print(structure.Skill)
	case "tree":
		return treeCmd(args[1:])
	case "show":
		return showCmd(args[1:])
	case "find":
		return findCmd(args[1:])
	case "rules":
		return rulesCmd(args[1:])
	case "links":
		return linksCmd(args[1:])
	case "flow":
		return flowCmd(args[1:])
	case "help", "-h", "--help":
		fmt.Print(agentUsage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command \"agent %s\"\n\n%s", args[0], agentUsage)
		os.Exit(2)
	}
	return nil
}

// parseNames accepts flags anywhere, one folder, and then up to max names.
func parseNames(fs *flag.FlagSet, args []string, max int) (string, []string, error) {
	var rest []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return "", nil, err
		}
		if fs.NArg() == 0 {
			break
		}
		rest = append(rest, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(rest) == 0 {
		return "", nil, fmt.Errorf("expected a folder, the one holding hl/ and fsl/")
	}
	if len(rest) > max+1 {
		return "", nil, fmt.Errorf("too many names after the folder")
	}
	return rest[0], rest[1:], nil
}

func layerFlag(fs *flag.FlagSet, def, usage string) *string { return fs.String("layer", def, usage) }

func validLayer(l string) error {
	if l != "hl" && l != "fsl" {
		return fmt.Errorf("--layer is hl or fsl, not %q", l)
	}
	return nil
}

// look loads the sysdef and one layer of it, and refuses a layer it does not have.
func look(root, layer string) (*structure.View, error) {
	if err := validLayer(layer); err != nil {
		return nil, err
	}
	m, err := model.Load(root)
	if err != nil {
		return nil, err
	}
	if len(m.Meta.Kinds[layer]) == 0 {
		other := map[string]string{"hl": "fsl", "fsl": "hl"}[layer]
		return nil, fmt.Errorf("%s has no %s layer. Use --layer %s", root, strings.ToUpper(layer), other)
	}
	return structure.Look(m, layer), nil
}

// inView resolves a name to a unit or actor the layer shows.
func inView(v *structure.View, name string) (string, error) {
	f, err := structure.Resolve(v.M, name)
	if err != nil {
		return "", err
	}
	if !v.Has(f) {
		return "", fmt.Errorf("%s is not in the %s layer", f, strings.ToUpper(v.Layer))
	}
	if !v.IsNode(f) {
		return "", fmt.Errorf("%s is a %s, not a unit. Use `sysdef agent show` for it, or name its unit, %s", f, strings.ReplaceAll(v.Kind(f), "_", " "), v.NodeOf(f))
	}
	return f, nil
}

func treeCmd(args []string) error {
	fs := flag.NewFlagSet("tree", flag.ExitOnError)
	layer := layerFlag(fs, "hl", "which layer to show: hl (the intent) or fsl (the implementation)")
	depth := fs.Int("depth", 0, "how many levels to show (0: all)")
	root, names, err := parseNames(fs, args, 1)
	if err != nil {
		return err
	}
	v, err := look(root, *layer)
	if err != nil {
		return err
	}
	under := v.Root
	if len(names) == 1 {
		if under, err = inView(v, names[0]); err != nil {
			return err
		}
	}
	v.Tree(os.Stdout, under, *depth)
	return nil
}

func showCmd(args []string) error {
	fs := flag.NewFlagSet("show", flag.ExitOnError)
	layer := layerFlag(fs, "", "show only this layer: hl or fsl (default: both, one after the other)")
	root, names, err := parseNames(fs, args, 1)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return fmt.Errorf("show needs a name. Run `sysdef agent tree %s` to see them", root)
	}
	m, err := model.Load(root)
	if err != nil {
		return err
	}
	f, err := structure.Resolve(m, names[0])
	if err != nil {
		return err
	}
	layers, err := layersOf(m, *layer)
	if err != nil {
		return err
	}
	structure.Show(os.Stdout, m, f, layers)
	return nil
}

// layersOf is the one layer asked for, or every layer the sysdef has.
func layersOf(m *model.Model, layer string) ([]string, error) {
	if layer != "" {
		return []string{layer}, validLayer(layer)
	}
	var out []string
	for _, l := range model.Layers {
		if len(m.Meta.Kinds[l]) > 0 {
			out = append(out, l)
		}
	}
	return out, nil
}

func rulesCmd(args []string) error {
	fs := flag.NewFlagSet("rules", flag.ExitOnError)
	layer := layerFlag(fs, "", "show only this layer: hl or fsl (default: both)")
	mustNot := fs.Bool("must-not", false, "only the things that must never happen")
	root, names, err := parseNames(fs, args, 1)
	if err != nil {
		return err
	}
	m, err := model.Load(root)
	if err != nil {
		return err
	}
	layers, err := layersOf(m, *layer)
	if err != nil {
		return err
	}
	under := m.Meta.System
	if len(names) == 1 {
		if under, err = structure.Resolve(m, names[0]); err != nil {
			return err
		}
		if k := m.Entities[under].Kind; k != "unit" && k != "actor" {
			return fmt.Errorf("%s is a %s, not a unit. Use `sysdef agent show` for it", under, strings.ReplaceAll(k, "_", " "))
		}
	}
	for i, l := range layers {
		if i > 0 {
			fmt.Println()
		}
		structure.Look(m, l).Rules(os.Stdout, under, *mustNot)
	}
	return nil
}

func findCmd(args []string) error {
	fs := flag.NewFlagSet("find", flag.ExitOnError)
	layer := layerFlag(fs, "", "search only this layer: hl or fsl (default: both)")
	root, words, err := parseNames(fs, args, 100)
	if err != nil {
		return err
	}
	if len(words) == 0 {
		return fmt.Errorf("find needs some text to look for")
	}
	m, err := model.Load(root)
	if err != nil {
		return err
	}
	layers, err := layersOf(m, *layer)
	if err != nil {
		return err
	}
	structure.Find(os.Stdout, m, strings.Join(words, " "), layers)
	return nil
}

func linksCmd(args []string) error {
	fs := flag.NewFlagSet("links", flag.ExitOnError)
	layer := layerFlag(fs, "hl", "which layer to show: hl (the intent) or fsl (the implementation)")
	min := fs.Int("min", 1, "only connections with at least this many references")
	root, names, err := parseNames(fs, args, 2)
	if err != nil {
		return err
	}
	v, err := look(root, *layer)
	if err != nil {
		return err
	}
	for i := range names {
		if names[i], err = inView(v, names[i]); err != nil {
			return err
		}
	}
	switch len(names) {
	case 2:
		v.BetweenText(os.Stdout, names[0], names[1])
	case 1:
		v.Links(os.Stdout, names[0], *min)
	default:
		v.Links(os.Stdout, v.Root, *min)
	}
	return nil
}

func flowCmd(args []string) error {
	fs := flag.NewFlagSet("flow", flag.ExitOnError)
	layer := layerFlag(fs, "", "show only this layer: hl or fsl (default: every layer that has the behavior)")
	depth := fs.Int("depth", 3, "how many behaviors deep to follow")
	root, names, err := parseNames(fs, args, 1)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return fmt.Errorf("flow needs a behavior. `sysdef agent find` searches for one")
	}
	if *depth < 1 {
		return fmt.Errorf("--depth is at least 1")
	}
	m, err := model.Load(root)
	if err != nil {
		return err
	}
	f, err := structure.BehaviorIn(m, names[0])
	if err != nil {
		return err
	}
	layers, err := layersOf(m, *layer)
	if err != nil {
		return err
	}
	n := 0
	for _, l := range layers {
		if m.Entities[f].Layers[l] == nil {
			continue
		}
		if n > 0 {
			fmt.Println()
		}
		structure.Look(m, l).Flow(os.Stdout, f, *depth)
		n++
	}
	if n == 0 {
		return fmt.Errorf("%s is not in the %s layer", f, strings.ToUpper(*layer))
	}
	return nil
}
