package version

var Version = "0.9.0"

func UserAgent() string {
	return "Galaxie/" + Version + " (https://github.com/boris22100/galaxie)"
}
