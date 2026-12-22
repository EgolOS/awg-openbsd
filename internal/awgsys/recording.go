// Package awgsys provides the System facade and a recording fake for testing.
package awgsys

import (
	"context"
	"os"
	"reflect"
	"sync"
)

// Call records a single call to the System facade.
type Call struct {
	Method string
	Args   []any
	Result Result
}

// Result holds the return values of a facade method.
type Result struct {
	Stdout string
	Stderr string
	Code   int
	Error  error
	Info   os.FileInfo
	Data   []byte
	Value  string
	DirEnt []os.DirEntry
	PID    int
	Lines  []string
}

// Recording is a fake System that records every call and returns scripted results.
type Recording struct {
	mu       sync.Mutex
	calls    []Call
	scripted map[string][]Result // method name -> queue of results
	index    map[string]int      // method name -> next scripted result index
}

// NewRecording creates a new recording fake.
func NewRecording() *Recording {
	return &Recording{
		scripted: make(map[string][]Result),
		index:    make(map[string]int),
	}
}

// Calls returns a copy of all recorded calls in order.
func (r *Recording) Calls() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	calls := make([]Call, len(r.calls))
	copy(calls, r.calls)
	return calls
}

// Script sets the scripted results for a method. Each call consumes one result.
// When scripted results are exhausted, zero values are returned.
func (r *Recording) Script(method string, results []Result) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.scripted[method] = results
	r.index[method] = 0
}

// ScriptSingle sets a single scripted result for a method (repeated for all calls).
func (r *Recording) ScriptSingle(method string, result Result) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.scripted[method] = []Result{result}
	r.index[method] = 0
}

// record appends a call and returns the next scripted result (or zero).
func (r *Recording) record(method string, args []any, result Result) Result {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, Call{Method: method, Args: args, Result: result})
	idx := r.index[method]
	if idx < len(r.scripted[method]) {
		result = r.scripted[method][idx]
		r.index[method] = idx + 1
	}
	return result
}

// Exec implements the System interface for recording.
func (r *Recording) Exec(ctx context.Context, o ExecOpts) (stdout, stderr string, code int, err error) {
	args := []any{o.Argv, o.Stdin, o.Env, o.ReplaceEnv, o.Dir, o.Timeout}
	res := r.record("Exec", args, Result{})
	return res.Stdout, res.Stderr, res.Code, res.Error
}

func (r *Recording) Stat(path string) (os.FileInfo, error) {
	args := []any{path}
	res := r.record("Stat", args, Result{})
	return res.Info, res.Error
}

func (r *Recording) ReadFile(path string) ([]byte, error) {
	args := []any{path}
	res := r.record("ReadFile", args, Result{})
	return res.Data, res.Error
}

func (r *Recording) WriteFile(path string, data []byte, mode os.FileMode) error {
	args := []any{path, data, mode}
	res := r.record("WriteFile", args, Result{})
	return res.Error
}

// CreateExclusive implements the O_EXCL create for recording.
func (r *Recording) CreateExclusive(path string, data []byte, mode os.FileMode) error {
	args := []any{path, data, mode}
	res := r.record("CreateExclusive", args, Result{})
	return res.Error
}

// StartDetached implements the detached process launch for recording. The
// scripted Result.PID is the child pid; Result.Error is a failed launch.
func (r *Recording) StartDetached(argv []string) (int, error) {
	args := []any{argv}
	res := r.record("StartDetached", args, Result{})
	return res.PID, res.Error
}

// Terminate implements SIGTERM-by-pid for recording.
func (r *Recording) Terminate(pid int) error {
	args := []any{pid}
	res := r.record("Terminate", args, Result{})
	return res.Error
}

// OpenStream implements the line stream over a running command for recording.
// The scripted Result.Lines are yielded in order; Result.Error fails the open.
func (r *Recording) OpenStream(argv []string) (LineStream, error) {
	args := []any{argv}
	res := r.record("OpenStream", args, Result{})
	if res.Error != nil {
		return nil, res.Error
	}
	return &recordingStream{lines: res.Lines}, nil
}

type recordingStream struct {
	lines []string
	index int
}

func (s *recordingStream) Next() (string, bool) {
	if s.index >= len(s.lines) {
		return "", false
	}
	line := s.lines[s.index]
	s.index++
	return line, true
}

func (s *recordingStream) Close() error { return nil }

func (r *Recording) Rename(oldpath, newpath string) error {
	args := []any{oldpath, newpath}
	res := r.record("Rename", args, Result{})
	return res.Error
}

func (r *Recording) Mkdir(path string, mode os.FileMode) error {
	args := []any{path, mode}
	res := r.record("Mkdir", args, Result{})
	return res.Error
}

func (r *Recording) MkdirAll(path string, mode os.FileMode) error {
	args := []any{path, mode}
	res := r.record("MkdirAll", args, Result{})
	return res.Error
}

func (r *Recording) Lstat(path string) (os.FileInfo, error) {
	args := []any{path}
	res := r.record("Lstat", args, Result{})
	return res.Info, res.Error
}

func (r *Recording) ReadDir(path string) ([]os.DirEntry, error) {
	args := []any{path}
	res := r.record("ReadDir", args, Result{})
	return res.DirEnt, res.Error
}

func (r *Recording) Remove(path string) error {
	args := []any{path}
	res := r.record("Remove", args, Result{})
	return res.Error
}

func (r *Recording) Chown(path string, uid, gid int) error {
	args := []any{path, uid, gid}
	res := r.record("Chown", args, Result{})
	return res.Error
}

func (r *Recording) Symlink(target, link string) error {
	args := []any{target, link}
	res := r.record("Symlink", args, Result{})
	return res.Error
}

func (r *Recording) Getenv(key string) string {
	args := []any{key}
	res := r.record("Getenv", args, Result{})
	return res.Value
}

func (r *Recording) ResolvConf() string {
	args := []any{}
	res := r.record("ResolvConf", args, Result{Value: "/etc/resolv.conf"})
	return res.Value
}

func (r *Recording) HostnameFile() string {
	args := []any{}
	res := r.record("HostnameFile", args, Result{Value: "/etc/hostname"})
	return res.Value
}

// AssertCalls checks that the recorded calls match the expected sequence.
// Each expected call specifies the method name and a function to validate args.
// This is a helper for tests to assert exact call ordering.
func (r *Recording) AssertCalls(t TestingT, expected []ExpectedCall) {
	r.mu.Lock()
	calls := make([]Call, len(r.calls))
	copy(calls, r.calls)
	r.mu.Unlock()

	if len(calls) != len(expected) {
		t.Errorf("call count mismatch: got %d calls, want %d\nGot:\n%s\nWant:\n%s",
			len(calls), len(expected), formatCalls(calls), formatExpected(expected))
		return
	}
	for i, exp := range expected {
		got := calls[i]
		if got.Method != exp.Method {
			t.Errorf("call %d: method = %s, want %s", i, got.Method, exp.Method)
			continue
		}
		if exp.CheckArgs != nil {
			exp.CheckArgs(t, got.Args)
		}
	}
}

// ExpectedCall describes an expected call for AssertCalls.
type ExpectedCall struct {
	Method    string
	CheckArgs func(TestingT, []any)
}

// TestingT is the subset of *testing.T needed for assertions.
type TestingT interface {
	Errorf(format string, args ...any)
	Helper()
}

func formatCalls(calls []Call) string {
	var out string
	for i, c := range calls {
		out += formatCall(i, c.Method, c.Args)
	}
	return out
}

func formatExpected(expected []ExpectedCall) string {
	var out string
	for i, e := range expected {
		out += formatCall(i, e.Method, nil)
	}
	return out
}

func formatCall(i int, method string, args []any) string {
	var out string
	if args != nil {
		out += " " + formatArgs(args)
	}
	return "#%d: %s%s\n"
}

func formatArgs(args []any) string {
	var out string
	for i, a := range args {
		if i > 0 {
			out += ", "
		}
		out += reflect.TypeOf(a).String()
	}
	return out
}
