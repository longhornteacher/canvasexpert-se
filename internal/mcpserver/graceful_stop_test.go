package mcpserver

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"canvasexpertse/internal/workflow"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestCommandChild is the stand-in child Engine; it only runs when re-executed by these tests.
func TestCommandChild(t *testing.T) {
	mode := os.Getenv("CSE_CMD_MODE")
	if os.Getenv("CSE_CMD_CHILD") != "1" {
		return
	}
	if mode == "exit3" {
		fmt.Println("Results: synthetic")
		os.Exit(3)
	}
	if mode == "workload" || mode == "workloadpartial" {
		fmt.Println(`{"text":"Listed only","workload":{"checked_at":"2026-12-12T18:00:00Z","state":"complete","courses":[]}}`)
		if mode == "workloadpartial" {
			os.Exit(3)
		}
		os.Exit(0)
	}
	if mode == "pullpartial" {
		fmt.Println("Pull outcome: partial; courses/Synthetic/packet.md; failed assignment 11: report retrieval")
		os.Exit(3)
	}
	// "batch": three independent items; a stdin close asks it to stop before the next one.
	if os.Getenv("CSE_STOP_ON_STDIN_CLOSE") == "1" {
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			workflow.RequestStop()
		}()
	}
	for i := 1; i <= 3; i++ {
		if workflow.StopRequested() {
			fmt.Printf("stopped before item %d\n", i)
			os.Exit(3)
		}
		fmt.Printf("item %d started\n", i)
		time.Sleep(500 * time.Millisecond)
		fmt.Printf("item %d done\n", i)
	}
	os.Exit(0)
}

func TestListWorkloadChildTransport(t *testing.T) {
	for _, mode := range []string{"workload", "workloadpartial"} {
		s := childServer(mode)
		original := s.newChild
		var gotArgs []string
		s.newChild = func(args []string) *exec.Cmd { gotArgs = append([]string(nil), args...); return original(args) }
		out, err := s.command(context.Background(), "pull-work", "--session", "--list")
		if err != nil || out.Workload == nil || out.Text != "Listed only" || !strings.Contains(strings.Join(gotArgs, " "), "--workload-json") {
			t.Fatalf("transport: %+v %v %v", out, gotArgs, err)
		}
		if mode == "workloadpartial" && (out.State != "incomplete" || out.Outcome != "partial") {
			t.Fatalf("partial: %+v", out)
		}
		if !strings.Contains(resultText(out), `workload: {"checked_at":`) {
			t.Fatalf("MCP text missing workload: %s", resultText(out))
		}
	}
}

func TestPartialPullSurvivesCommandAndSDK(t *testing.T) {
	ctx := context.Background()
	s := childServer("pullpartial")
	s.ctx = ctx
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	addActionTool(server, "pull_work", "synthetic pull", false, func(ctx context.Context, _ *mcp.CallToolRequest, in PullWorkInput) (TextOutput, error) {
		return s.longCommand(ctx, "pull-work", in.Course)
	})
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "pull_work", Arguments: map[string]any{"course": "Synthetic"}})
	if err != nil || result.IsError {
		t.Fatalf("partial pull became a tool failure: %+v %v", result, err)
	}
	content, ok := result.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(content.Text, "courses/Synthetic/packet.md") || !strings.Contains(content.Text, "failed assignment 11") || !strings.HasPrefix(content.Text, "state: incomplete\noutcome: partial\n\n") {
		t.Fatalf("partial packets/outcomes lost through SDK: %+v", result)
	}
}

func childServer(mode string) *Server {
	return &Server{root: os.TempDir(), newChild: func([]string) *exec.Cmd {
		c := exec.Command(os.Args[0], "-test.run=^TestCommandChild$")
		c.Env = append(os.Environ(), "CSE_CMD_CHILD=1", "CSE_CMD_MODE="+mode)
		return c
	}}
}

func TestExit3IsAStructuredResultNotAToolError(t *testing.T) {
	out, err := childServer("exit3").command(context.Background(), "post", "results.md")
	if err != nil || out.Outcome != "partial" || out.State != "incomplete" || !strings.Contains(out.Text, "Results: synthetic") {
		t.Fatalf("exit 3 should return the outcomes as a result: %+v %v", out, err)
	}
	out, err = childServer("exit3").command(context.Background(), "set-file-access", "x")
	if err != nil || out.Outcome != "held" {
		t.Fatalf("a single-target command that held: %+v %v", out, err)
	}
}

// Cancelling during item 2 lets item 2 finish and be reported, and item 3 never starts.
func TestCancelFinishesTheInFlightItemAndDoesNotStartTheNext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(700 * time.Millisecond); cancel() }()
	out, err := childServer("batch").command(ctx, "post", "results.md")
	if err != nil {
		t.Fatalf("a graceful stop is a result, not an error: %v", err)
	}
	for _, want := range []string{"item 1 done", "item 2 started", "item 2 done", "stopped before item 3"} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("missing %q in:\n%s", want, out.Text)
		}
	}
	if strings.Contains(out.Text, "item 3 started") || out.Outcome != "partial" {
		t.Fatalf("the next item must not start after a cancel: %+v", out)
	}
}

func TestTimeLimitStopsGracefullyAndSaysSo(t *testing.T) {
	old := commandTimeout
	commandTimeout = 700 * time.Millisecond
	t.Cleanup(func() { commandTimeout = old })
	out, err := childServer("batch").command(context.Background(), "post", "results.md")
	if err != nil || !strings.Contains(out.Text, "Stopped at the time limit") || strings.Contains(out.Text, "item 3 started") {
		t.Fatalf("time limit: %+v %v", out, err)
	}
}

// The direct writers must be asked to stop, not killed, or their report is lost.
func TestCancelStopsDirectWritersGracefully(t *testing.T) {
	for _, command := range []string{"set-submission", "set-dates", "set-quiz-result", "clear-work"} {
		t.Run(command, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			go func() { time.Sleep(200 * time.Millisecond); cancel() }()
			out, err := childServer("batch").command(ctx, command)
			if err != nil || out.Outcome != "partial" || !strings.Contains(out.Text, "stopped before item") {
				t.Fatalf("%+v %v", out, err)
			}
		})
	}
}
