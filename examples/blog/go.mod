module github.com/par-taheri/shaheen/examples/blog

go 1.27

require (
	github.com/par-taheri/shaheen v0.0.0
	github.com/par-taheri/shaheen/ui v0.0.0
)

replace (
	github.com/par-taheri/shaheen => ../..
	github.com/par-taheri/shaheen/ui => ../../ui
)
