package main

import "fmt"

var Version = "dev"
var Commit = "unknown"
var Branch = "unknown"
var BuildTime = "unknown"

func main() {
	fmt.Printf("my-service %s (%s, %s, %s)\\n", Version, Commit, Branch, BuildTime)
}
