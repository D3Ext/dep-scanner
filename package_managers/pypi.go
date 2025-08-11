package package_managers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// PypiScanner implementa la interfaz Scanner
type PypiScanner struct{}

// Name retorna el nombre del scanner
func (p PypiScanner) Name() string {
	return "pypi"
}

func (p PypiScanner) ScanForConfusion(fileName string, content []byte) map[string]string {
	rawResults := p.scanForConfusionInternal(fileName, content)
	results := make(map[string]string, len(rawResults))
	for _, dep := range rawResults {
		results[dep] = ""
	}
	return results
}

func (p PypiScanner) scanForConfusionInternal(fileName string, content []byte) []string {
	var results []string
	dependencies := pypiParseFile(content)

	for _, dep := range dependencies {
		if !pypiPackageExists(dep) {
			results = append(results, dep)
		}
	}
	return results
}

// pypiPackageExists verifica si el paquete existe en PyPI
func pypiPackageExists(packageName string) bool {
	url := fmt.Sprintf("https://pypi.org/pypi/%s/json", packageName)
	client := &http.Client{Timeout: 10 * time.Second}

	resp, err := client.Get(url)
	if err != nil {
		// No panic, consideramos no encontrado en caso de error
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode == 200 {
		var respJSON map[string]interface{}
		body, _ := io.ReadAll(resp.Body)
		if err := json.Unmarshal(body, &respJSON); err == nil {
			if info, ok := respJSON["info"].(map[string]interface{}); ok {
				if version, ok := info["version"].(string); ok {
					if strings.Contains(version, "999") || strings.Contains(version, "9.9.9") {
						fmt.Printf("*** Potential exploited confusion in ---> %s ***\n", packageName)
					}
				}
			}
		}
		return true
	}
	return false
}

// pypiParseFile analiza un requirements.txt y devuelve lista de dependencias
func pypiParseFile(content []byte) []string {
	var dependencies []string
	reader := bufio.NewReader(strings.NewReader(string(content)))

	for {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			break
		}
		line = strings.TrimSpace(line)

		// Ignorar comentarios y líneas vacías
		if line == "" || strings.HasPrefix(line, "#") {
			if err == io.EOF {
				break
			}
			continue
		}

		// Extraer solo el nombre del paquete (antes de ==, >=, <=, etc.)
		sepIdx := strings.IndexAny(line, "=<>")
		if sepIdx > 0 {
			line = strings.TrimSpace(line[:sepIdx])
		}

		if line != "" {
			dependencies = append(dependencies, line)
		}

		if err == io.EOF {
			break
		}
	}
	return dependencies
}

