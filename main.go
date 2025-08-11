package main

import (
	"encoding/json"
	"encoding/base64"
	"time"
	"flag"
	"fmt"
	"path/filepath"
	"io"
	"net/http"
	"os"
	"crypto/tls"
	"net"
	"strings"

	"github.com/D3Ext/dep-scanner/package_managers"
)

const version string = "v1.0"

var verbose bool
var timeout int

func banner() string {
	var banner string

	banner += " ____                  ____\n"
	banner += "|  _ \\  ___ _ __      / ___|  ___ __ _ _ __  _ __   ___ _ __\n"
	banner += "| | | |/ _ \\ '_ \\ ____\\___ \\ / __/ _` | '_ \\| '_ \\ / _ \\ '__|\n"
	banner += "| |_| |  __/ |_) |_____|__) | (_| (_| | | | | | | |  __/ |\n"
	banner += "|____/ \\___| .__/     |____/ \\___\\__,_|_| |_|_| |_|\\___|_|\n"
	banner += "           |_|"

	return banner
}


func helpPanel() {
	fmt.Println(`
Usage of dep-scanner:
  INPUT:
    -o, -org string         github organization to scan (i.e. microsoft)
    -d, -dir string         local directory to analyse
    -e, -exclude string     comma separated list of repos to exclude from scan
    -token string           file containing your github access token (default = ./github_access_token)

  CONFIG:
    -a, -agent string       user agent to include on requests (default = generic agent)
    -p, -proxy string       proxy to send requests through (i.e. http://127.0.0.1:8080)
    -t, -timeout int        milliseconds to wait before each request timeout (default = 5000)
    -q, -quiet              print neither banner nor logging, only print output
    -v, -verbose            print extra information

  INFO:
    -version      show dep-scanner version
    -h, -help     print help panel

Examples:
  dep-scanner -org example_org
  dep-scanner -dir ~/project -verbose
  dep-scanner -org example_org -p http://127.0.0.1:8080 -t 6000
	`)
}

func CreateHttpClient(timeout int) *http.Client {
	// define timeout
	t := time.Duration(timeout) * time.Millisecond

	var transport = &http.Transport{
		Proxy:             http.ProxyFromEnvironment,
		MaxIdleConns:      30,
		IdleConnTimeout:   time.Second,
		DisableKeepAlives: true,
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true}, // Disable ssl verify
		DialContext: (&net.Dialer{
			Timeout:   t,
			KeepAlive: time.Second,
		}).DialContext,
	}

	redirect := func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse // Don't follow redirect
	}

	client := &http.Client{ // Create requests client
		Transport:     transport,
		CheckRedirect: redirect,
		Timeout:       t,
	}

	return client
}

var manifestFiles = map[string]package_managers.Scanner{
	"*.csproj":          package_managers.NugetScanner{},
	"packages.config":   package_managers.NugetScanner{},
	"build.gradle":      package_managers.MavenScanner{},
	"build.gradle.kts":  package_managers.MavenScanner{},
	"*pom.xml":          package_managers.MavenScanner{},
	"composer.lock":     package_managers.PackagistScanner{},
	"composer.json":     package_managers.PackagistScanner{},
	"requirements.txt":  package_managers.PypiScanner{},
	"package-lock.json": package_managers.NpmScanner{},
	"package.json":      package_managers.NpmScanner{},
}

type fileTreeEntry struct {
	Path string
}

type OrganizationScanner struct {
	organizationName string
	excludeRepos     []string
	accessToken      string
	headers          map[string]string
	fileTrees        map[string][]fileTreeEntry
}

func NewOrganizationScanner(orgName string, excludeRepos []string, user_agent string, accessToken string) *OrganizationScanner {
	headers := map[string]string{"User-Agent": user_agent, "Authorization": fmt.Sprintf("Bearer %s", accessToken)}
	return &OrganizationScanner{
		organizationName: orgName,
		excludeRepos:     excludeRepos,
		accessToken:      accessToken,
		headers:          headers,
		fileTrees:        make(map[string][]fileTreeEntry),
	}
}

func (o *OrganizationScanner) scanAllRepos() error {
	for repo := range o.getOrganizationRepositories() {
		if err := o.scanRepo(repo); err != nil {
			fmt.Fprintf(os.Stderr, "Error scanning repo %s: %v\n", repo, err)
		}
	}
	return nil
}

func (o *OrganizationScanner) scanRepo(repoName string) error {
	fmt.Printf("Scanning repository %s\n", repoName)
	var results int = 0

	for manifestFile, scanner := range manifestFiles {

		for path := range o.getFilePaths(repoName, manifestFile) {
			results += 1
			fmt.Printf("  (%s) Scanning file %s\n", scanner.Name(), path)
			content, err := o.getFileContent(repoName, path)
			if err != nil {
				fmt.Fprintf(os.Stderr, "  Failed to get file content for %s: %v\n", path, err)
				continue
			}

			results := scanner.ScanForConfusion(path, content)
			if len(results) > 0 {
				fmt.Printf(`
***************************************************************
Packages used in %s (file: %s) that do not exist in the registry: %v
***************************************************************
`, repoName, path, results)
			}
		}
	}

	if (verbose) && (results == 0) {
		fmt.Println("  This repo has no package files to scan")
	}

	return nil
}

func (o *OrganizationScanner) getOrganizationRepositories() <-chan string {
	ch := make(chan string)
	go func() {
		defer close(ch)
		page := 1
		for {
			url := fmt.Sprintf("https://api.github.com/orgs/%s/repos?per_page=100&page=%d", o.organizationName, page)
			req, _ := http.NewRequest("GET", url, nil)
			for k, v := range o.headers {
				req.Header.Set(k, v)
			}

			client := CreateHttpClient(timeout)

			resp, err := client.Do(req)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Failed to get repositories: %v\n", err)
				return
			}

			if resp.StatusCode != 200 {
				fmt.Fprintf(os.Stderr, "Failed to get repositories. Status: %d\n", resp.StatusCode)
				return
			}

			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()

			repos := parseRepos(body)
			if len(repos) == 0 {
				break
			}

			for _, repo := range repos {
				if contains(o.excludeRepos, repo) {
					continue
				}

				ch <- repo
			}

			page++
		}
	}()
	return ch
}

func parseRepos(body []byte) []string {
	type repo struct {
		FullName string `json:"full_name"`
	}

	var repos []repo
	err := json.Unmarshal(body, &repos)
	if err != nil {
		fmt.Printf("Error parsing repos JSON: %v\n", err)
		return nil
	}

	if verbose {
		fmt.Println("[+] Found repositories:")
		for _, org_r := range repos {
			fmt.Println("  " + org_r.FullName)
		}

		fmt.Println()
	}

	fullNames := make([]string, 0, len(repos))
	for _, r := range repos {
		fullNames = append(fullNames, r.FullName)
	}

	return fullNames
}

func (o *OrganizationScanner) getFilePaths(repoName string, filePattern string) <-chan string {
	ch := make(chan string)
	go func() {
		defer close(ch)
		if o.fileTrees[repoName] == nil {
			if err := o.getRepositoryFileTree(repoName); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to get file tree for %s: %v\n", repoName, err)
				return
			}
		}
		pattern := strings.TrimPrefix(filePattern, "*")
		for _, file := range o.fileTrees[repoName] {
			if strings.HasSuffix(file.Path, pattern) || file.Path == pattern {
				ch <- file.Path
			}
		}
	}()
	return ch
}

func (o *OrganizationScanner) getRepositoryFileTree(repoName string) error {
    branch, err := o.getDefaultRepoBranch(repoName)
    if err != nil {
        return err
    }

    url := fmt.Sprintf("https://api.github.com/repos/%s/git/trees/%s?recursive=1", repoName, branch)

		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return err
    }

    for k, v := range o.headers {
        req.Header.Set(k, v)
    }

		client := CreateHttpClient(timeout)

    resp, err := client.Do(req)
    if err != nil {
				return err
    }
    defer resp.Body.Close()
    
		if resp.StatusCode != 200 {
        return fmt.Errorf("failed to get repo tree: %s", resp.Status)
    }

    body, err := io.ReadAll(resp.Body)
    if err != nil {
        return err
    }

    var treeResponse struct {
        Tree []fileTreeEntry `json:"tree"`
    }

    if err := json.Unmarshal(body, &treeResponse); err != nil {
        return err
    }

    o.fileTrees[repoName] = treeResponse.Tree

    return nil
}

func (o *OrganizationScanner) getDefaultRepoBranch(repoName string) (string, error) {
    url := fmt.Sprintf("https://api.github.com/repos/%s", repoName)

    req, err := http.NewRequest("GET", url, nil)
    if err != nil {
        return "", err
    }

    for k, v := range o.headers {
        req.Header.Set(k, v)
    }

		client := CreateHttpClient(timeout)

    resp, err := client.Do(req)
    if err != nil {
        return "", err
    }
    defer resp.Body.Close()
    
		if resp.StatusCode != 200 {
        return "", fmt.Errorf("failed to get repo details: %s", resp.Status)
    }

    body, err := io.ReadAll(resp.Body)
    if err != nil {
        return "", err
    }

    var repoInfo struct {
        DefaultBranch string `json:"default_branch"`
    }

    if err := json.Unmarshal(body, &repoInfo); err != nil {
        return "", err
    }

    return repoInfo.DefaultBranch, nil
}

func (o *OrganizationScanner) getFileContent(repoName string, filePath string) ([]byte, error) {
    url := fmt.Sprintf("https://api.github.com/repos/%s/contents/%s", repoName, filePath)
    
		req, err := http.NewRequest("GET", url, nil)
    if err != nil {
        return nil, err
    }

    for k, v := range o.headers {
        req.Header.Set(k, v)
    }

		client := CreateHttpClient(timeout)

    resp, err := client.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()

    if resp.StatusCode != 200 {
        return nil, fmt.Errorf("failed to get file content: %s", resp.Status)
    }

    body, err := io.ReadAll(resp.Body)
    if err != nil {
        return nil, err
    }

    var contentResponse struct {
        Content     string `json:"content"`
        Encoding    string `json:"encoding"`
        DownloadURL string `json:"download_url"`
    }

    if err := json.Unmarshal(body, &contentResponse); err != nil {
        return nil, err
    }

    if contentResponse.Content != "" && contentResponse.Encoding == "base64" {
        decodedContent, err := base64.StdEncoding.DecodeString(contentResponse.Content)
        if err != nil {
            return nil, err
        }
        return decodedContent, nil
    }

    if contentResponse.DownloadURL != "" {
				req2, err := http.NewRequest("GET", contentResponse.DownloadURL, nil)
				if err != nil {
						return nil, err
				}

				for k, v := range o.headers {
						req.Header.Set(k, v)
				}

				client := CreateHttpClient(timeout)

				resp2, err := client.Do(req2)
				if err != nil {
						return nil, err
				}
				defer resp2.Body.Close()

        if resp2.StatusCode != 200 {
            return nil, fmt.Errorf("failed to download file content from download_url: %s", resp2.Status)
        }

        fileContent, err := io.ReadAll(resp2.Body)
        if err != nil {
            return nil, err
        }

        return fileContent, nil
    }

    return nil, fmt.Errorf("no content found and no download_url available")
}

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func scanLocalDirectory(dir string) error {
	return filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}

		for pattern, scanner := range manifestFiles {
			if matched, _ := filepath.Match(pattern, filepath.Base(path)); matched {
				fmt.Println("Scanning local file", path)
				content, err := os.ReadFile(path)
				if err != nil {
					return err
				}

				//fmt.Println(string(path))
				results := scanner.ScanForConfusion(path, content)
				if len(results) > 0 {
					fmt.Printf("  Possible dependency confusion found in %s: %+v\n", path, results)
				}
			}
		}

		return nil
	})
}

func StartTimer() time.Time {
	return time.Now()
}

// this function receives a time and
// returns the difference between current time and given time
func TimerDiff(t1 time.Time) time.Duration {
	t2 := time.Now()
	diff := t2.Sub(t1)

	return diff.Round(10 * time.Millisecond)
}

func main() {
	var org string
	var local_dir string
	var exclude string
	var token_file string
	var user_agent string
	var proxy string
	var quiet bool
	var version bool
	var help bool

	flag.StringVar(&org, "o", "", "")
	flag.StringVar(&org, "org", "", "")
	flag.StringVar(&local_dir, "d", "", "")
	flag.StringVar(&local_dir, "dir", "", "")
	flag.StringVar(&exclude, "e", "", "")
	flag.StringVar(&exclude, "exclude", "", "")
	flag.StringVar(&token_file, "token", "./github_access_token", "")
	flag.StringVar(&user_agent, "a", "Mozilla/5.0 (X11; Linux x86_64; rv:78.0) Gecko/20100101 Firefox/78.0", "")
	flag.StringVar(&user_agent, "agent", "Mozilla/5.0 (X11; Linux x86_64; rv:78.0) Gecko/20100101 Firefox/78.0", "")
	flag.StringVar(&proxy, "p", "", "")
	flag.StringVar(&proxy, "proxy", "", "")
	flag.IntVar(&timeout, "t", 5000, "")
	flag.IntVar(&timeout, "timeout", 5000, "")
	flag.BoolVar(&quiet, "q", false, "")
	flag.BoolVar(&quiet, "quiet", false, "")
	flag.BoolVar(&verbose, "v", false, "")
	flag.BoolVar(&verbose, "verbose", false, "")
	flag.BoolVar(&version, "version", false, "")
	flag.BoolVar(&help, "h", false, "")
	flag.BoolVar(&help, "help", false, "")

	flag.Parse()

	t1 := StartTimer()

	if version {
		fmt.Println("dep-scanner version: v0.1")
		os.Exit(0)
	}

	if !quiet {
		fmt.Println(banner())
	}

	if help {
		helpPanel()
		os.Exit(0)
	}

	if quiet && verbose {
		fmt.Println("Verbose (-v/-verbose) and Quiet (-q/-quiet) cannot be enabled at the same time")
	}

	if proxy != "" {
		os.Setenv("HTTP_PROXY", proxy)
		os.Setenv("HTTPS_PROXY", proxy)
	}

	if org == "" && local_dir == "" {
		fmt.Println("\nOrganization name (-o/-org) or local directory (-d/-dir) is required")
		os.Exit(1)
	}

	excludeRepos := []string{}
	if exclude != "" {
		excludeRepos = strings.Split(exclude, ",")
	}

	if !quiet {
		fmt.Println("\n[!] Use with caution")
	}

	if org != "" {
		fmt.Println("[*] Scanning " + org + "'s repositories...\n")

		token, err := os.ReadFile(token_file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading GitHub token: %v\n", err)
			os.Exit(1)
		}

		scanner := NewOrganizationScanner(org, excludeRepos, user_agent, strings.TrimSpace(string(token)))
		err = scanner.scanAllRepos()
		if err != nil {
			fmt.Fprintf(os.Stderr, "[-] Error scanning organization: %v\n", err)
			os.Exit(1)
		}

	} else if local_dir != "" {
		if !quiet {
			fmt.Println("[*] Scanning folder: " + local_dir + "\n")
		}

		err := scanLocalDirectory(local_dir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[-] Error scanning local directory: %v\n", err)
			os.Exit(1)
		}
	}

	fmt.Println("\n[+] Elapsed time:", TimerDiff(t1))
}


