package package_managers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// PackagistScanner implementa la interfaz Scanner
type PackagistScanner struct{}

// Name retorna el nombre del scanner
func (p PackagistScanner) Name() string {
	return "packagist"
}

// ScanForConfusion escanea composer.json o composer.lock y detecta dependencias inexistentes
func (p PackagistScanner) ScanForConfusion(fileName string, content []byte) map[string]string {
	results := make(map[string]string)
	dependencies := packagistParseFile(fileName, content)

	for _, deps := range dependencies {
		for depName, depVersion := range deps {
			if depName != "php" && !strings.HasPrefix(depName, "ext-") && !packagistPackageExists(depName) {
				results[depName] = depVersion
			}
		}
	}
	return results
}

// packagistPackageExists verifica si el paquete existe en Packagist
func packagistPackageExists(packageName string) bool {
	url := fmt.Sprintf("https://repo.packagist.org/p2/%s.json", packageName)
	client := &http.Client{Timeout: 10 * time.Second}

	resp, err := client.Get(url)
	if err != nil {
		// No panic; consideramos no encontrado en caso de error
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode == 200 {
		var respJSON map[string]interface{}
		body, _ := io.ReadAll(resp.Body)
		if err := json.Unmarshal(body, &respJSON); err == nil {
			if pkgMap, ok := respJSON["packages"].(map[string]interface{}); ok {
				if pkgList, ok := pkgMap[packageName].([]interface{}); ok && len(pkgList) > 0 {
					if first, ok := pkgList[0].(map[string]interface{}); ok {
						if version, ok := first["version"].(string); ok {
							if strings.Contains(version, "999") || strings.Contains(version, "9.9.9") {
								fmt.Printf("*** Potential exploited confusion in ---> %s ***\n", packageName)
							}
						}
					}
				}
			}
		}
		return true
	}
	return false
}

// packagistParseFile analiza composer.json o composer.lock y extrae dependencias
func packagistParseFile(fileName string, content []byte) map[string]map[string]string {
	results := make(map[string]map[string]string)

	var fileJSON map[string]interface{}
	if err := json.Unmarshal(content, &fileJSON); err != nil {
		// No panic; retorna mapa vacío
		return results
	}

	// composer.json
	if _, ok := fileJSON["require"]; ok && !strings.Contains(fileName, "lock") {
		results["dependencies"] = toStringMap(fileJSON["require"])
	}

	if _, ok := fileJSON["require-dev"]; ok {
		results["dev_dependencies"] = toStringMap(fileJSON["require-dev"])
	}

	// composer.lock
	if _, ok := fileJSON["packages"]; ok && strings.Contains(fileName, "lock") {
		if deps, ok := fileJSON["packages"].(map[string]interface{}); ok {
			if req, ok := deps["require"]; ok {
				results["composer-lock_requires"] = toStringMap(req)
			}
		}
	}

	return results
}

// toStringMap convierte un map[string]interface{} a map[string]string
func toStringMap(v interface{}) map[string]string {
	m := make(map[string]string)
	if raw, ok := v.(map[string]interface{}); ok {
		for k, val := range raw {
			if str, ok := val.(string); ok {
				m[k] = str
			}
		}
	}
	return m
}
