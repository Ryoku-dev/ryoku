// How long a quit waits for the window to say it is done. The window flushes the design, then lets
// a running video compress finish (Go gives it 180 s, and hub.mts waits 195 s) and Music's save, so
// the wait must outlast them before it asks the person whether to quit without saving (G30).
export const QUIT_WAIT_MS = 240_000;
