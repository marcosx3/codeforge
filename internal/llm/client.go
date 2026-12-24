package llm

import "context"

type Client interface {
	Generate(
		ctx context.Context,
		instructions string,
		input string,
	) (string, error)
}
