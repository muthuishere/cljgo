package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	var (
		in    = flag.String("in", "", "DSL source (.cljg)")
		swift = flag.String("swift", "", "output .swift path")
		kt    = flag.String("kotlin", "", "output .kt path")
		pkg   = flag.String("package", "dev.cljgo.s81", "Kotlin package")
	)
	flag.Parse()

	if *in == "" {
		fmt.Fprintln(os.Stderr, "usage: emitter -in tasks.cljg [-swift out.swift] [-kotlin out.kt]")
		os.Exit(2)
	}
	src, err := os.ReadFile(*in)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	prog, ds := Analyze(string(src))
	if len(ds) > 0 {
		// Diagnostics are the product, not an afterthought: name the thing,
		// give the location, and never emit from a program that did not
		// validate. A generator that emits broken code on bad input is worse
		// than one that refuses.
		for _, d := range ds {
			fmt.Fprintf(os.Stderr, "%s:%d: error: %s\n", *in, d.Line, d.Msg)
		}
		fmt.Fprintf(os.Stderr, "\n%d error(s); nothing emitted\n", len(ds))
		os.Exit(1)
	}

	if *swift != "" {
		if err := os.WriteFile(*swift, []byte(EmitSwift(prog)), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		fmt.Println("wrote", *swift)
	}
	if *kt != "" {
		if err := os.WriteFile(*kt, []byte(EmitKotlin(prog, *pkg)), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		fmt.Println("wrote", *kt)
	}
	fmt.Printf("%d view(s), %d event(s)\n", len(prog.Views), len(prog.Events))
}
