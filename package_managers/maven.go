package package_managers

import (
	//"bytes"
	"encoding/xml"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// MavenScanner implementa la interfaz Scanner
type MavenScanner struct{}

// Name retorna el nombre del scanner
func (m MavenScanner) Name() string {
	return "maven"
}

func (m MavenScanner) ScanForConfusion(fileName string, content []byte) map[string]string {
    rawResults := m.ScanForConfusionInternal(fileName, content) // llamamos a la función que devuelve map[string]*string
    results := make(map[string]string)
    for k, v := range rawResults {
        if v != nil {
            results[k] = *v
        } else {
            results[k] = ""
        }
    }
    return results
}

func (m MavenScanner) ScanForConfusionInternal(fileName string, content []byte) map[string]*string {
	results := make(map[string]*string)

	var dependencies []MavenDependency
	if strings.Contains(fileName, "build.gradle") {
		dependencies = parseGradleFile(string(content))
	} else {
		dependencies = parsePomFile(string(content))
	}

	for _, dep := range dependencies {
		if !mavenPackageExists(dep.GroupID, dep.ArtifactID, dep.Version) {
			key := fmt.Sprintf("%s/%s", dep.GroupID, dep.ArtifactID)
			results[key] = dep.Version
		}
	}

	return results
}

// MavenDependency representa un dependency de Maven
type MavenDependency struct {
	GroupID    string
	ArtifactID string
	Version    *string // puede ser nil
}

// mavenPackageExists comprueba si un artifact existe en Maven Central
func mavenPackageExists(groupID, artifactID string, version *string) bool {
	client := &http.Client{Timeout: 10 * time.Second}

	var url string
	if version != nil {
		url = fmt.Sprintf("https://repo1.maven.org/maven2/%s/%s/%s/%s-%s.pom",
			groupID, artifactID, *version, artifactID, *version)
	} else {
		url = fmt.Sprintf("https://repo1.maven.org/maven2/%s/%s", groupID, artifactID)
	}

	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	return resp.StatusCode != 404
}

// isNumericVersion verifica si una versión es solo números y puntos
func isNumericVersion(s string) bool {
	re := regexp.MustCompile(`[^0-9.]`)
	return !re.MatchString(s)
}

// parseGradleFile extrae dependencias de un build.gradle
func parseGradleFile(content string) []MavenDependency {
	var result []MavenDependency

	// Buscar bloque dependencies { ... }
	blockRe := regexp.MustCompile(`dependencies\s*{\s*([\s\S]*?)\s*}`)
	match := blockRe.FindStringSubmatch(content)
	if match == nil {
		return result
	}

	depsBlock := match[1]

	// Dependencias con versión explícita
	withVerRe := regexp.MustCompile(`['"]([\w\-.]+:[\w\-.]+:[\w\-.\$]+)`)
	for _, m := range withVerRe.FindAllStringSubmatch(depsBlock, -1) {
		parts := strings.Split(m[1], ":")
		var version *string
		if strings.Contains(parts[2], "$") {
			version = nil
		} else {
			version = &parts[2]
		}
		result = append(result, MavenDependency{
			GroupID:    strings.ReplaceAll(parts[0], ".", "/"),
			ArtifactID: parts[1],
			Version:    version,
		})
	}

	// Dependencias sin versión
	noVerRe := regexp.MustCompile(`['"]([\w\-.]+:[\w\-.]+)`)
	for _, m := range noVerRe.FindAllStringSubmatch(depsBlock, -1) {
		parts := strings.Split(m[1], ":")
		result = append(result, MavenDependency{
			GroupID:    strings.ReplaceAll(parts[0], ".", "/"),
			ArtifactID: parts[1],
			Version:    nil,
		})
	}

	return result
}

func parsePomFile(content string) []MavenDependency {
	var result []MavenDependency
	properties := make(map[string]string)

	cleanContent, err := removeNamespace(content)
	if err != nil {
		return result
	}

	type Dependency struct {
		GroupID    string `xml:"groupId"`
		ArtifactID string `xml:"artifactId"`
		Version    string `xml:"version"`
	}
	type Project struct {
		Properties   map[string]string `xml:"properties"`
		Dependencies []Dependency      `xml:"dependencies>dependency"`
	}

	var project Project
	if err := xml.Unmarshal([]byte(cleanContent), &project); err != nil {
		return result
	}

	// Guardamos propiedades
	for k, v := range project.Properties {
		properties[k] = v
	}

	// Procesar dependencias
	for _, dep := range project.Dependencies {
		groupID := resolveProperty(dep.GroupID, properties)
		artifactID := resolveProperty(dep.ArtifactID, properties)
		var version *string
		if dep.Version != "" {
			v := resolveProperty(dep.Version, properties)
			if isNumericVersion(v) {
				version = &v
			}
		}
		if groupID != "" && artifactID != "" {
			groupID = strings.ReplaceAll(groupID, ".", "/")
			result = append(result, MavenDependency{
				GroupID:    groupID,
				ArtifactID: artifactID,
				Version:    version,
			})
		}
	}

	return result
}

// removeNamespace elimina namespaces del XML
func removeNamespace(data string) (string, error) {
	// Reemplazamos namespaces tipo <ns:tag> por <tag>
	re := regexp.MustCompile(`xmlns(:\w+)?="[^"]+"`)
	clean := re.ReplaceAllString(data, "")
	re2 := regexp.MustCompile(`<\w+:`)
	clean = re2.ReplaceAllString(clean, "<")
	re3 := regexp.MustCompile(`</\w+:`)
	clean = re3.ReplaceAllString(clean, "</")
	return clean, nil
}

// resolveProperty reemplaza ${prop} usando el mapa de propiedades
func resolveProperty(val string, props map[string]string) string {
	re := regexp.MustCompile(`\$\{(.*?)\}`)
	matches := re.FindStringSubmatch(val)
	if len(matches) > 1 {
		if p, ok := props[matches[1]]; ok {
			return p
		}
	}
	return val
}

