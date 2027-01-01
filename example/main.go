package main

import (
	laravel "go.laravel.com"

	"example/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
