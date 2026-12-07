// Package wire is the protocol every Oni program speaks on its sockets: the
// frames, the messages, the op names and the types they carry.
//
// A connection opens with one ready byte, then carries typed frames. A
// request names an op and answers with one reply; in between, either side
// may send events, and a request that streams sends input and output frames.
//
// Every time in a message is unix milliseconds unless its field says
// seconds.
package wire
