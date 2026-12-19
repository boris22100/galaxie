package version

var Version = "1.1.3"

func UserAgent() string {
	return "Galaxie/" + Version + " (https://github.com/boris22100/galaxie)"
}
