package version

var Version = "dev"

func UserAgent() string {
	return "Galaxie/" + Version + " ([https://github.com/boris22100/galaxie](https://github.com/boris22100/galaxie))"
}
