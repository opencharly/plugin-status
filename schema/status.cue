package schema

import "github.com/opencharly/spec/schema"

// The arguments of `charly status`.
#StatusArgument: {
	// The deployments to show, each by its name (`web`, or `web.db` for one written inside it). Without a name, every
	// deployment that the project's documents and this machine's local document write.
	deployment?: [...schema.#Ref]
}

// One deployment, as `charly status --format json` prints it: `status` is what its driver observes, or `error` says why
// there is no answer.
#StatusReport: {
	name!:   schema.#Ref
	kind?:   schema.#Word
	status?: schema.#StatusOutput
	error?:  schema.#Text
}

// Show the state of deployments.
#StatusSubcommand: schema.#CommandRow & {
	deadline: "1m"
	mutates:  false
	argument: #StatusArgument
	place: ["deployment"]
}
