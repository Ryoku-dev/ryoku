package savers

import "testing"

func TestSafeCleansTerminalOutput(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{
			name: "coloured test runner",
			in: "\x1b[1m=== RUN   TestParse\x1b[0m\n" +
				"\x1b[32m--- PASS: TestParse (0.00s)\x1b[0m   \n" +
				"\x1b[31;1m--- FAIL: TestWrite (0.02s)\x1b[0m\n" +
				"    \x1b]8;;file:///src/write_test.go\x07write_test.go:41\x1b]8;;\x1b\\: got 3, want 4\t \n" +
				"\x1b(B\x1b7FAIL\x1b8\x1b[?25h\n",
			want: "=== RUN   TestParse\n" +
				"--- PASS: TestParse (0.00s)\n" +
				"--- FAIL: TestWrite (0.02s)\n" +
				"    write_test.go:41: got 3, want 4\n" +
				"FAIL\n",
		},
		{
			name: "progress bar rewrites",
			in: "Downloading model  12% [##        ]\rDownloading model  57% [######    ]\rDownloading model 100% [##########]\r\n" +
				"Verifying...\r\x1b[2K\rVerified\r\n" +
				" 40%|████      | 4/10\r100%|██████████| 10/10\n",
			want: "Downloading model 100% [##########]\n" +
				"Verified\n" +
				"100%|██████████| 10/10\n",
		},
		{
			name: "cleared line keeps its last drawing",
			in:   "Resolving deltas: 100% (812/812)\r                                \r\n",
			want: "Resolving deltas: 100% (812/812)\n",
		},
		{
			name: "unterminated title does not swallow later lines",
			in:   "\x1b]0;build\nstep one\nstep two\x1b",
			want: "0;build\nstep one\nstep two",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := NewSession(Safe, nil)
			if got := s.ToolResult(tc.in); got != tc.want {
				t.Fatalf("got\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}
