package main

import (
	"context"
	"fmt"
	"os"
)

func main() {
	ctx := context.Background()
	if err := RunServer(ctx, os.Stdout, os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "Error :%v", err)
		os.Exit(1)
	}
}
