package package_managers

// Scanner define el comportamiento que debe tener cada "scanner" de paquetes
type Scanner interface {
	ScanForConfusion(fileName string, content []byte) map[string]string
	Name() string
}

