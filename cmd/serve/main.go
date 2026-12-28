// Command serve runs the plugin as a process of its own, on the descriptors core hands it (D-PROTO-2).
package main

import (
	status "github.com/opencharly/plugin-status"
	"github.com/opencharly/spec/transport"
)

func main() { transport.Serve(status.NewServer()) }
