package package_managers

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"path/filepath"
	"time"
)

// NugetScanner implementa la interfaz Scanner
type NugetScanner struct{}

// Name retorna el nombre del scanner
func (n NugetScanner) Name() string {
	return "nuget"
}

// ScanForConfusion implementa el escaneo para NuGet
func (n NugetScanner) ScanForConfusion(fileName string, content []byte) map[string]string {
	results := make(map[string]string)
	dependencies := parseNugetFile(fileName, content)

	for packageID, version := range dependencies {
		if !nugetPackageExists(packageID) {
			results[packageID] = version
		}
	}
	return results
}

// nugetPackageExists comprueba si un paquete existe en NuGet
func nugetPackageExists(packageID string) bool {
	client := &http.Client{Timeout: 10 * time.Second}
	url := fmt.Sprintf("https://api.nuget.org/v3/registration5-semver1/%s/index.json", strings.ToLower(packageID))

	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	return resp.StatusCode != 404
}

// parseItemGroup lee los <PackageReference> de un ItemGroup
func parseItemGroup(itemGroup *xmlNode) map[string]string {
	packages := make(map[string]string)
	for _, pkgRef := range itemGroup.ChildrenByTag("PackageReference") {
		packageID := pkgRef.Attr("Include")
		version := pkgRef.Attr("Version")

		// Si falta alguna, buscar en nodos hijos
		if packageID == "" || version == "" {
			for _, child := range pkgRef.Children {
				if child.Tag == "Version" {
					version = child.Text
				}
				if child.Tag == "Include" {
					packageID = child.Text
				}
			}
		}

		if packageID != "" && version != "" {
			packages[packageID] = version
		}
	}
	return packages
}

// parsePackage lee un <package> del packages.config
func parsePackage(pkg *xmlNode) (string, string, bool) {
	packageID := pkg.Attr("id")
	version := pkg.Attr("version")

	if packageID == "" || version == "" {
		for _, child := range pkg.Children {
			if child.Tag == "Version" {
				version = child.Text
			}
		}
		if packageID == "" || version == "" {
			return "", "", false
		}
	}
	return packageID, version, true
}

// xmlNode es un helper para recorrer XML en forma simple
type xmlNode struct {
	Tag      string
	Attrs    map[string]string
	Text     string
	Children []*xmlNode
}

func (n *xmlNode) Attr(name string) string {
	if v, ok := n.Attrs[name]; ok {
		return v
	}
	return ""
}

func (n *xmlNode) ChildrenByTag(tag string) []*xmlNode {
	var res []*xmlNode
	for _, c := range n.Children {
		if c.Tag == tag {
			res = append(res, c)
		}
	}
	return res
}

// parseXML convierte bytes XML en un xmlNode raíz
func parseXML(data []byte) (*xmlNode, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var root *xmlNode
	var stack []*xmlNode

	for {
		tok, err := decoder.Token()
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}

		switch t := tok.(type) {
		case xml.StartElement:
			node := &xmlNode{
				Tag:   t.Name.Local,
				Attrs: make(map[string]string),
			}
			for _, attr := range t.Attr {
				node.Attrs[attr.Name.Local] = attr.Value
			}
			if len(stack) == 0 {
				root = node
			} else {
				stack[len(stack)-1].Children = append(stack[len(stack)-1].Children, node)
			}
			stack = append(stack, node)

		case xml.EndElement:
			stack = stack[:len(stack)-1]

		case xml.CharData:
			if len(stack) > 0 {
				text := strings.TrimSpace(string(t))
				if text != "" {
					stack[len(stack)-1].Text = text
				}
			}
		}
	}
	return root, nil
}

// parseNugetFile procesa un archivo .csproj o packages.config
func parseNugetFile(fileName string, content []byte) map[string]string {
	result := make(map[string]string)

	root, err := parseXML(content)
	if err != nil {
		fmt.Printf("Error parsing %s\n", fileName)
		return result
	}

	if filepath.Base(fileName) == "packages.config" {
		if root.Tag != "packages" {
			return result
		}
		for _, pkg := range root.ChildrenByTag("package") {
			if id, ver, ok := parsePackage(pkg); ok {
				result[id] = ver
			}
		}
		return result
	}

	if root.Tag != "Project" {
		return result
	}
	for _, itemGroup := range root.ChildrenByTag("ItemGroup") {
		for k, v := range parseItemGroup(itemGroup) {
			result[k] = v
		}
	}
	return result
}

