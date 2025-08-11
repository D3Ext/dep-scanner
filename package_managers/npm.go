package package_managers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// NpmScanner implementa la interfaz Scanner
type NpmScanner struct{}

// Name retorna el nombre del scanner
func (n NpmScanner) Name() string {
	return "npm"
}

// ScanForConfusion escanea package.json o package-lock.json y detecta paquetes inexistentes
func (n NpmScanner) ScanForConfusion(fileName string, content []byte) map[string]string {
	results := make(map[string]string)
	dependencies := npmParseFile(fileName, content)

	for _, depsList := range dependencies {
		for depName, depVersion := range depsList {
			if !npmPackageExists(depName) {
				results[depName] = depVersion
			}
		}
	}
	return results
}

// npmPackageExists verifica si un paquete existe en el registro de npm
func npmPackageExists(packageName string) bool {
	url := fmt.Sprintf("https://registry.npmjs.org/%s/latest", packageName)
	client := &http.Client{Timeout: 10 * time.Second}

	resp, err := client.Get(url)
	if err != nil {
		// No panic, solo consideramos que no existe en caso de error
		return false
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == 404 {
		if strings.Contains(string(body), "version not found") {
			// ignoramos (como en Python)
		} else if strings.Contains(string(body), "Not Found") {
			return false
		} else {
			fmt.Println(string(body), " for ", url)
		}
	} else if resp.StatusCode == 200 {
		var respJSON map[string]interface{}
		if err := json.Unmarshal(body, &respJSON); err == nil {
			if version, ok := respJSON["version"].(string); ok {
				if strings.Contains(version, "999") || strings.Contains(version, "9.9.9") {
					fmt.Printf("*** Potential exploited confusion in ---> %s ***\n", packageName)
				}
			}
		}
	}
	return true
}

// npmParseFile analiza package.json o package-lock.json y extrae dependencias
func npmParseFile(fileName string, content []byte) map[string]map[string]string {
	results := make(map[string]map[string]string)
	var fileJSON map[string]interface{}

	if err := json.Unmarshal(content, &fileJSON); err != nil {
		fmt.Println("Error parsing NPM file -", err)
		return results
	}

	// package.json
	if deps, ok := fileJSON["dependencies"].(map[string]interface{}); ok && !strings.Contains(fileName, "lock") {
		results["dependencies"] = convertStringMap(deps)
	}

	if devDeps, ok := fileJSON["devDependencies"].(map[string]interface{}); ok {
		results["dev_dependencies"] = convertStringMap(devDeps)
	}

	// package-lock.json (v1)
	if deps, ok := fileJSON["dependencies"].(map[string]interface{}); ok && strings.Contains(fileName, "lock") {
		for _, depData := range deps {
			if depMap, ok := depData.(map[string]interface{}); ok {
				if requires, ok := depMap["requires"].(map[string]interface{}); ok {
					results["package-lock_requires"] = convertStringMap(requires)
				}
			}
		}
	}

	// package-lock.json (v2 / v3)
	if packages, ok := fileJSON["packages"].(map[string]interface{}); ok && strings.Contains(fileName, "lock") {
		if rootPkg, ok := packages[""].(map[string]interface{}); ok {
			if deps, ok := rootPkg["dependencies"].(map[string]interface{}); ok {
				results["package-lock_dependencies"] = convertStringMap(deps)
			}
		}
	}

	return results
}

// convertStringMap convierte map[string]interface{} a map[string]string
func convertStringMap(input map[string]interface{}) map[string]string {
	output := make(map[string]string)
	for k, v := range input {
		if strVal, ok := v.(string); ok {
			output[k] = strVal
		}
	}
	return output
}

