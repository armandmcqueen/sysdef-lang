package main

// These tests build the real binary and run it, so they cover what a user gets:
// output, exit codes, flag parsing, and the files the commands read and write.

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var bin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sysdef-test")
	if err != nil {
		panic(err)
	}
	bin = filepath.Join(dir, "sysdef")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		fmt.Fprintln(os.Stderr, string(out))
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type result struct {
	code           int
	stdout, stderr string
}

// run executes the binary. env entries are added to the environment.
func run(t *testing.T, env []string, args ...string) result {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), env...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		t.Fatal(err)
	}
	return result{cmd.ProcessState.ExitCode(), out.String(), errb.String()}
}

func (r result) expect(t *testing.T, code int, stdout, stderr string) {
	t.Helper()
	if r.code != code || !strings.Contains(r.stdout, stdout) || !strings.Contains(r.stderr, stderr) {
		t.Errorf("want exit %d, stdout containing %q, stderr containing %q\ngot exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr, r.code, r.stdout, r.stderr)
	}
}

func repo(parts ...string) string {
	return filepath.Join(append([]string{"..", ".."}, parts...)...)
}

func kioskCopy(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(repo("testdata", "kiosk"))); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func linksFile(root string) string { return filepath.Join(root, ".sysdef", "spine", "links.json") }

// Two of the kiosk's three HL requirements, three links, all correct.
const goodLinks = `{"version":1,"generated_by":"test","items":[
 {"req":"Kiosk.charge_without_ticket",
  "refined_by":[{"fqn":"Kiosk.Till.hold_before_capture","quote":"The card is only held, not charged"}],
  "met_by":[{"fqn":"Kiosk.Till.purchase","step":"2b","quote":"release the hold so the visitor is not charged"}]},
 {"req":"Kiosk.ticket_for_every_payment","refined_by":[],
  "met_by":[{"fqn":"Kiosk.Printer.print","step":2,"quote":"Render the ticket"}]}]}`

func TestTopLevel(t *testing.T) {
	version, _ := os.ReadFile(repo("VERSION"))
	run(t, nil, "version").expect(t, 0, string(version), "")
	run(t, nil, "--version").expect(t, 0, string(version), "")
	run(t, nil, "help").expect(t, 0, "sysdef spine links check <folder>", "")
	run(t, nil).expect(t, 2, "", "sysdef check <folder>")
	run(t, nil, "frobnicate").expect(t, 2, "", `unknown command "frobnicate"`)
}

func TestCheck(t *testing.T) {
	t.Run("a clean sysdef", func(t *testing.T) {
		r := run(t, nil, "check", repo("testdata", "kiosk"))
		r.expect(t, 0, "4 files, 17 names, 10 references\n", "")
		r.expect(t, 0, "  hl   5 unit, 2 actor, 2 must, 1 must_not, 1 data, 90 words\n", "")
		r.expect(t, 0, "  fsl  3 unit, 1 must, 1 must_not, 2 behavior, 1 data, 1 config, 141 words\nno problems\n", "")
	})
	t.Run("the examples in this repository are clean", func(t *testing.T) {
		run(t, nil, "check", repo("examples", "openclaw")).expect(t, 0, "18 files, 111 names, 125 references\n", "")
		run(t, nil, "check", repo("examples", "fileserver")).expect(t, 0, "8 files, 20 names, 27 references\n", "")
	})
	t.Run("problems are listed and the exit code says so", func(t *testing.T) {
		root := kioskCopy(t)
		writeFile(t, filepath.Join(root, "hl", "Kiosk", "Till.yaml"),
			"component: Kiosk.Till\ndescription: Asks the [Kiosk.Robot].\ncolour: red\n")
		r := run(t, nil, "check", root)
		r.expect(t, 1, "problem: hl/Kiosk/Till.yaml: unknown field colour\n", "sysdef: 2 problems")
		r.expect(t, 1, "problem: hl/Kiosk/Till.yaml: unresolved reference Kiosk.Robot (in Kiosk.Till)\n", "")
		if strings.Contains(r.stdout, "no problems") {
			t.Error("says no problems")
		}
	})
	t.Run("things that are not a sysdef", func(t *testing.T) {
		run(t, nil, "check").expect(t, 1, "", "expected one folder")
		run(t, nil, "check", "a", "b").expect(t, 1, "", "expected one folder")
		run(t, nil, "check", filepath.Join(t.TempDir(), "missing")).expect(t, 1, "", "sysdef:")
		run(t, nil, "check", t.TempDir()).expect(t, 1, "", "no hl/ or fsl/ folder")
		root := kioskCopy(t)
		writeFile(t, filepath.Join(root, "hl", "Kiosk.yaml"), "system: Kiosk\ndescription: [unclosed\n")
		run(t, nil, "check", root).expect(t, 1, "", "hl/Kiosk.yaml")
	})
}

func TestSpineSkill(t *testing.T) {
	r := run(t, nil, "spine", "skill")
	r.expect(t, 0, "---\nname: sysdef-spine-links\n", "")
	r.expect(t, 0, ".sysdef/spine/links.json", "")
}

func TestSpineLinksCheck(t *testing.T) {
	t.Run("no links file", func(t *testing.T) {
		run(t, nil, "spine", "links", "check", kioskCopy(t)).expect(t, 1, "", "no links file at ")
	})
	t.Run("every link passes", func(t *testing.T) {
		root := kioskCopy(t)
		writeFile(t, linksFile(root), goodLinks)
		r := run(t, nil, "spine", "links", "check", root)
		r.expect(t, 0, "2 of 3 HL requirements have an item\n3 of 3 links pass\nno item: Kiosk.Till.refund_on_failure\n", "")
	})
	t.Run("a link that fails is printed with its reason and quote", func(t *testing.T) {
		root := kioskCopy(t)
		writeFile(t, linksFile(root), strings.Replace(goodLinks, "Render the ticket", "Draw the ticket nicely", 1)+"\n")
		r := run(t, nil, "spine", "links", "check", root)
		r.expect(t, 1, "2 of 3 links pass\n", "1 links or items the reader will not show")
		r.expect(t, 1, "failing link: Kiosk.ticket_for_every_payment met_by -> Kiosk.Printer.print step 2: quote is not in the cited step\n    \"Draw the ticket nicely\"\n", "")
	})
	t.Run("an item for something that is not an HL requirement", func(t *testing.T) {
		root := kioskCopy(t)
		writeFile(t, linksFile(root), `{"version":1,"items":[{"req":"Kiosk.Till.purchase","refined_by":[],"met_by":[]}]}`)
		run(t, nil, "spine", "links", "check", root).expect(t, 1, `bad item: "Kiosk.Till.purchase" is not an HL requirement`, "1 links or items")
	})
	t.Run("a file that is not JSON", func(t *testing.T) {
		root := kioskCopy(t)
		writeFile(t, linksFile(root), "{")
		run(t, nil, "spine", "links", "check", root).expect(t, 1, "", "links.json")
	})
}

// fakeAgents puts stand-ins for `claude` and `codex` first on PATH. Each records how
// it was called, then does what a real agent would: writes $FAKE_LINKS to the links file.
func fakeAgents(t *testing.T, links string) (env []string, record string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in agents are shell scripts")
	}
	dir, rec := t.TempDir(), t.TempDir()
	script := `#!/bin/sh
for a in "$@"; do echo "$a"; done > "$FAKE_RECORD/args"
pwd -P > "$FAKE_RECORD/cwd"
cat > "$FAKE_RECORD/stdin"
echo "agent output"
[ -n "$FAKE_EXIT" ] && exit "$FAKE_EXIT"
mkdir -p .sysdef/spine && printf '%s' "$FAKE_LINKS" > .sysdef/spine/links.json
`
	for _, name := range []string{"claude", "codex"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return []string{"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"), "FAKE_RECORD=" + rec, "FAKE_LINKS=" + links}, rec
}

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestSpineLinksRunsTheAgent(t *testing.T) {
	absBin := bin // the path the binary reports for itself

	t.Run("claude, by default", func(t *testing.T) {
		root := kioskCopy(t)
		env, rec := fakeAgents(t, goodLinks)
		r := run(t, env, "spine", "links", root)
		// The agent's own output is passed through, then the check runs on what it wrote.
		r.expect(t, 0, "agent output\n\n2 of 3 HL requirements have an item\n3 of 3 links pass\n", "")

		realRoot, _ := filepath.EvalSymlinks(root)
		if got := strings.TrimSpace(read(t, filepath.Join(rec, "cwd"))); got != realRoot {
			t.Errorf("agent ran in %s, want the sysdef folder %s", got, realRoot)
		}
		// Non-interactive, may edit files, and the only command it may run is this binary.
		want := "-p\n--permission-mode\nacceptEdits\n--allowedTools\nRead\nGlob\nGrep\nWrite\nEdit\nBash(" + absBin + ":*)\n"
		if got := read(t, filepath.Join(rec, "args")); got != want {
			t.Errorf("claude arguments:\n got %q\nwant %q", got, want)
		}
		// The prompt is the skill, plus where the folder and the binary are.
		prompt := read(t, filepath.Join(rec, "stdin"))
		skill := run(t, nil, "spine", "skill").stdout
		if !strings.HasPrefix(prompt, skill) || !strings.Contains(prompt, "`"+root+"`") || !strings.Contains(prompt, "`"+absBin+"`") {
			t.Errorf("prompt is not the skill plus this run's paths:\n%s", prompt[max(0, len(prompt)-400):])
		}
	})

	t.Run("codex, with a model, flags after the folder", func(t *testing.T) {
		root := kioskCopy(t)
		env, rec := fakeAgents(t, goodLinks)
		run(t, env, "spine", "links", root, "--agent", "codex", "--model", "some-model").expect(t, 0, "3 of 3 links pass", "")
		want := "exec\n--sandbox\nworkspace-write\n--skip-git-repo-check\n-C\n" + root + "\n--model\nsome-model\n-\n"
		if got := read(t, filepath.Join(rec, "args")); got != want {
			t.Errorf("codex arguments:\n got %q\nwant %q", got, want)
		}
		if !strings.Contains(read(t, filepath.Join(rec, "stdin")), "name: sysdef-spine-links") {
			t.Error("codex did not get the skill on stdin")
		}
	})

	t.Run("claude, with a model, flags before the folder", func(t *testing.T) {
		root := kioskCopy(t)
		env, rec := fakeAgents(t, goodLinks)
		run(t, env, "spine", "links", "--model=some-model", "--agent=claude", root).expect(t, 0, "3 of 3 links pass", "")
		if got := read(t, filepath.Join(rec, "args")); !strings.HasSuffix(got, "\n--model\nsome-model\n") {
			t.Errorf("claude arguments: %q", got)
		}
	})

	t.Run("the agent writes a wrong link: the command fails and says which", func(t *testing.T) {
		root := kioskCopy(t)
		env, _ := fakeAgents(t, strings.Replace(goodLinks, "Render the ticket", "Draw the ticket nicely", 1))
		run(t, env, "spine", "links", root).expect(t, 1, "failing link: Kiosk.ticket_for_every_payment", "1 links or items")
	})

	t.Run("the agent exits with an error", func(t *testing.T) {
		root := kioskCopy(t)
		env, _ := fakeAgents(t, goodLinks)
		run(t, append(env, "FAKE_EXIT=3"), "spine", "links", root).expect(t, 1, "agent output", "sysdef: claude: exit status 3")
		if _, err := os.Stat(linksFile(root)); err == nil {
			t.Error("a links file exists although the agent failed")
		}
	})

	t.Run("the agent finishes without writing a file", func(t *testing.T) {
		root := kioskCopy(t)
		env, _ := fakeAgents(t, goodLinks)
		os.WriteFile(filepath.Join(strings.TrimPrefix(strings.Split(env[0], string(os.PathListSeparator))[0], "PATH="), "claude"), []byte("#!/bin/sh\ncat > /dev/null\n"), 0o755)
		run(t, env, "spine", "links", root).expect(t, 1, "", "no links file at ")
	})

	t.Run("the agent is not installed", func(t *testing.T) {
		run(t, []string{"PATH=" + t.TempDir()}, "spine", "links", kioskCopy(t), "--agent", "codex").expect(t, 1, "", "codex is not installed or not on PATH")
	})

	t.Run("an agent the tool does not know", func(t *testing.T) {
		run(t, nil, "spine", "links", kioskCopy(t), "--agent", "hal").expect(t, 1, "", `unknown agent "hal" (expected one of: claude, codex)`)
	})

	t.Run("the folder is not a sysdef: the agent is never started", func(t *testing.T) {
		env, rec := fakeAgents(t, goodLinks)
		run(t, env, "spine", "links", t.TempDir()).expect(t, 1, "", "no hl/ or fsl/ folder")
		if _, err := os.Stat(filepath.Join(rec, "args")); err == nil {
			t.Error("the agent was started")
		}
	})
}

// The reader, end to end: start the real server, read the address it prints, fetch the page.
func TestSpineServes(t *testing.T) {
	root := kioskCopy(t)
	writeFile(t, linksFile(root), goodLinks)
	cmd := exec.Command(bin, "spine", "--no-open", root)
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()

	line := make(chan string, 1)
	go func() { s, _ := bufio.NewReader(stdout).ReadString('\n'); line <- strings.TrimSpace(s) }()
	var url string
	select {
	case url = <-line:
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not print its address")
	}
	if !strings.HasPrefix(url, "http://localhost:") {
		t.Fatalf("first line of output is %q, want the address", url)
	}
	for path, want := range map[string]string{"": "<!doctype html>", "model.json": `"system":"Kiosk"`, "links.json": `"generated_by":"test"`} {
		res, err := http.Get(url + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || !strings.Contains(strings.ToLower(string(body)), strings.ToLower(want)) {
			t.Errorf("/%s: %d, does not contain %q", path, res.StatusCode, want)
		}
	}

	t.Run("a port that is taken is an error, not a different port", func(t *testing.T) {
		port := url[strings.LastIndex(url, ":")+1 : len(url)-1]
		run(t, nil, "spine", "--no-open", "--port", port, root).expect(t, 1, "", "address already in use")
	})
	t.Run("a folder that is not a sysdef does not start a server", func(t *testing.T) {
		run(t, nil, "spine", "--no-open", t.TempDir()).expect(t, 1, "", "no hl/ or fsl/ folder")
	})
}

func TestMapsServes(t *testing.T) {
	root := kioskCopy(t)
	cmd := exec.Command(bin, "maps", "--no-open", root)
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()

	line := make(chan string, 1)
	go func() { s, _ := bufio.NewReader(stdout).ReadString('\n'); line <- strings.TrimSpace(s) }()
	var url string
	select {
	case url = <-line:
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not print its address")
	}
	if !strings.HasPrefix(url, "http://localhost:") {
		t.Fatalf("first line of output is %q, want the address", url)
	}
	for path, want := range map[string]string{"": "m14-neighbourhood.html", "m14-neighbourhood.html": "graph.js", "graph.js": "SG.layer", "vendor/d3.min.js": "d3js.org", "model.json": `"system":"Kiosk"`} {
		res, err := http.Get(url + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || !strings.Contains(string(body), want) {
			t.Errorf("/%s: %d, does not contain %q", path, res.StatusCode, want)
		}
	}

	t.Run("a port that is taken is an error, not a different port", func(t *testing.T) {
		port := url[strings.LastIndex(url, ":")+1 : len(url)-1]
		run(t, nil, "maps", "--no-open", "--port", port, root).expect(t, 1, "", "address already in use")
	})
	t.Run("a folder that is not a sysdef does not start a server", func(t *testing.T) {
		run(t, nil, "maps", "--no-open", t.TempDir()).expect(t, 1, "", "no hl/ or fsl/ folder")
	})
}

func TestCommandsForAgents(t *testing.T) {
	claw := repo("examples", "openclaw")
	run(t, nil, "agent", "tree", claw).expect(t, 0, "OpenClaw (HL, the intent): 19 units, 2 actors", "")
	run(t, nil, "agent", "tree", claw, "--layer", "fsl", "--depth", "1").expect(t, 0, "Gateway [10 parts, not shown", "")
	run(t, nil, "agent", "tree", "--depth", "1", claw, "Gateway").expect(t, 0, "\nOpenClaw.Gateway [8 parts", "")
	run(t, nil, "agent", "show", claw, "Access").expect(t, 0, "source: fsl/OpenClaw/Gateway/Access.yaml:1", "")
	run(t, nil, "agent", "links", claw, "Gateway", "--min", "2").expect(t, 0, "Queue -> Agent", "")
	run(t, nil, "agent", "links", claw, "Queue", "Agent").expect(t, 0, "Starts runs, steers them and aborts them.", "")

	run(t, nil, "agent", "rules", claw, "Access", "--layer", "hl").expect(t, 0, "must approval-is-explicit: A sender becomes approved only", "")
	run(t, nil, "agent", "find", claw, "command", "owner").expect(t, 0, "== FSL, the implementation ==", "")
	run(t, nil, "agent", "find", claw).expect(t, 1, "", "find needs some text")
	for _, c := range []string{"tree", "show", "links", "find", "rules", "flow", "skill"} {
		run(t, nil, "agent", "help").expect(t, 0, "sysdef agent "+c, "")
	}

	run(t, nil, "agent", "show", claw).expect(t, 1, "", "show needs a name")
	run(t, nil, "agent", "show", claw, "Nope").expect(t, 1, "", `nothing is named "Nope"`)
	run(t, nil, "agent", "tree", claw, "--layer", "il").expect(t, 1, "", `--layer is hl or fsl, not "il"`)
	run(t, nil, "agent", "tree", claw, "approval-is-explicit").expect(t, 1, "", "is a must, not a unit")
	run(t, nil, "agent", "links", claw, "Queue", "Agent", "Tools").expect(t, 1, "", "too many names")
	run(t, nil, "agent", "flow", claw, "check").expect(t, 0, "OpenClaw.Gateway.Access.check", "")
	run(t, nil, "agent", "flow", claw, "Access").expect(t, 1, "", "flow needs one of its behaviors:\n  OpenClaw.Gateway.Access.check")
	run(t, nil, "agent").expect(t, 2, "", "sysdef agent tree")
	run(t, nil, "agent", "nope").expect(t, 2, "", `unknown command "agent nope"`)
	run(t, nil, "tree", claw).expect(t, 2, "", `unknown command "tree"`)
	run(t, nil, "help").expect(t, 0, "sysdef agent skill", "")
	root := kioskCopy(t)
	os.RemoveAll(filepath.Join(root, "fsl"))
	run(t, nil, "agent", "tree", root, "--layer", "fsl").expect(t, 1, "", "has no FSL layer. Use --layer hl")
	run(t, nil, "agent", "show", root, "Till").expect(t, 0, "== HL, the intent ==", "")
}

// The skill is what an agent acts on, so every command in it has to work as written.
func TestSkillCommandsWork(t *testing.T) {
	r := run(t, nil, "agent", "skill")
	r.expect(t, 0, "---\nname: read-a-sysdef\ndescription: ", "")
	n := 0
	for _, line := range strings.Split(r.stdout, "\n") {
		if !strings.HasPrefix(line, "sysdef agent ") {
			continue
		}
		line, _, _ = strings.Cut(line, "   ") // the explanation beside it
		args := strings.Fields(strings.ReplaceAll(line, "<folder>", repo("examples", "openclaw")))[1:]
		if got := run(t, nil, args...); got.code != 0 || got.stdout == "" {
			t.Errorf("%s: exit %d, %s", line, got.code, got.stderr)
		}
		n++
	}
	if n < 8 {
		t.Errorf("found only %d commands in the skill", n)
	}
}

func TestAgentCommandsShowOnlyWhatWasAskedFor(t *testing.T) {
	kiosk := repo("testdata", "kiosk")
	for _, c := range [][]string{{"show", kiosk, "Till"}, {"find", kiosk, "ticket"}, {"rules", kiosk}} {
		both := run(t, nil, append([]string{"agent"}, c...)...).stdout
		if !strings.Contains(both, "== HL") || !strings.Contains(both, "== FSL") {
			t.Errorf("%s should cover both layers:\n%s", c[0], both)
		}
		one := run(t, nil, append(append([]string{"agent"}, c...), "--layer", "fsl")...).stdout
		if strings.Contains(one, "== HL") || !strings.Contains(one, "== FSL") {
			t.Errorf("%s --layer fsl should show only the FSL:\n%s", c[0], one)
		}
	}
	r := run(t, nil, "agent", "rules", kiosk, "Till")
	r.expect(t, 0, "refund_on_failure", "")
	if strings.Contains(r.stdout, "ticket_for_every_payment") {
		t.Errorf("the rules of one unit include another's:\n%s", r.stdout)
	}
	// A requirement is its exact words, however long: nothing is cut.
	root := kioskCopy(t)
	long := "It holds " + strings.Repeat("in every case ", 30) + "without exception."
	writeFile(t, filepath.Join(root, "hl", "Kiosk", "Till.yaml"), "component: Kiosk.Till\ndescription: Takes payment.\nmust:\n  always: "+long+"\n")
	run(t, nil, "agent", "show", root, "Till").expect(t, 0, "  always: "+long+"\n", "")
}
