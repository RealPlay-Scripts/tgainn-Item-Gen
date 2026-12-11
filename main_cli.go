//go:build !windows

package main

// Command-line version used for testing on non-Windows systems:
//   tgconv [-lua] [-merge] [-keepimg] -o out.json in1.lua in2.lua ...

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	out := flag.String("o", "items.json", "output file")
	lua := flag.Bool("lua", false, "write Lua entries instead of JSON")
	merge := flag.Bool("merge", false, "merge into existing output file")
	keep := flag.Bool("keepimg", false, "keep original image extensions")
	noExtra := flag.Bool("noextra", false, "don't write configItemCode/configAmmo, don't copy metadata")
	flag.Parse()
	opt := Options{WebpImages: !*keep, Merge: *merge, Format: "json", ItemCode: !*noExtra, AmmoConfig: !*noExtra, Metadata: !*noExtra}
	if *lua {
		opt.Format = "lua"
	}
	r := NewResult()
	for _, f := range flag.Args() {
		if err := r.AddFile(f, opt); err != nil {
			fmt.Println("ERROR:", err)
		}
	}
	for _, l := range r.Log {
		fmt.Println(l)
	}
	for _, w := range r.Warnings {
		fmt.Println("NOTE:", w)
	}
	if len(r.Items) == 0 {
		os.Exit(1)
	}
	msg, err := r.Write(*out, opt)
	if err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}
	fmt.Println(msg)
	for _, m := range r.WriteExtras(*out, opt) {
		fmt.Println(m)
	}
}
