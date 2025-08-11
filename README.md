<p align="center">
  <h1 align="center">dep-scanner</h1>
  <h4 align="center">Dependency Confusion Scanner</h4>
</p>

<p align="center">

  <a href="https://opensource.org/licenses/MIT">
    <img src="https://img.shields.io/badge/license-MIT-_red.svg">
  </a>

  <a href="https://github.com/D3Ext/dep-scanner/issues">
    <img src="https://img.shields.io/badge/contributions-welcome-brightgreen.svg?style=flat">
  </a>

  <a href="https://goreportcard.com/report/github.com/D3Ext/dep-scanner">
    <img src="https://goreportcard.com/badge/github.com/D3Ext/dep-scanner" alt="go report card">
  </a>

</p>

<p align="center">
  <a href="#introduction">Introduction</a> •
  <a href="#installation">Installation</a> •
  <a href="#usage">Usage</a>
</p>

# Introduction

This is my own dependency confusion scanner. It is capable of detecting missing dependencies from multiple package managers. Designed for bug bounty.

Feel free to contribute by reporting issues.

# Features

This are some of the most notable features of this scanner:

- Multiple dependency providers are supported (npm, pypi, maven, nuget, packagist)
- Speed and concurrency
- Easy and malleable usage via CLI arguments
- Coded in Golang to provide the best performance

# Installation

In order to install this tool, you just need to clone the repository and compile the code:

```
$ git clone https://github.com/D3Ext/dep-scanner
$ cd dep-scanner
$ go build .
```

You will also need a private GitHub access token. GitHub API allows unauthenticated requests but with a rate limit of 60 requests per hour meanwhile authenticated users have a rate limit of 5000 requests per hour

# Usage

```
 ____                  ____
|  _ \  ___ _ __      / ___|  ___ __ _ _ __  _ __   ___ _ __
| | | |/ _ \ '_ \ ____\___ \ / __/ _` | '_ \| '_ \ / _ \ '__|
| |_| |  __/ |_) |_____|__) | (_| (_| | | | | | | |  __/ |
|____/ \___| .__/     |____/ \___\__,_|_| |_|_| |_|\___|_|
           |_|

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
```

You can test how this tool work with the `vuln_poc/` folder which contains a set of files with missing dependencies. You can test it like this:

```sh
dep-scanner -dir vuln_poc
```

# Demo

<img src="demo.png">

# References

Inspired and motivated by some awesome tools like this:

```
https://medium.com/@alex.birsan/dependency-confusion-4a5d60fec610
https://www.aquasec.com/cloud-native-academy/supply-chain-security/dependency-confusion/
https://www.activestate.com/resources/quick-reads/dependency-confusion/
https://www.cobalt.io/blog/a-pentesters-guide-to-dependency-confusion-attacks
https://www.blazeinfosec.com/post/dependency-confusion-exploitation/
https://github.com/visma-prodsec/confused
https://github.com/doyensec/confuser
https://github.com/benjamin-mauss/depenfusion
```

# License

This project is under MIT license

Copyright © 2025, *D3Ext*


