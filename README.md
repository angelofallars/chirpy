# Chirpy

Chirpy is a social media network similar to Twitter.

This is a project built by following Boot.dev's [Learn HTTP Servers in Go](https://www.boot.dev/courses/learn-http-servers-golang) course.

## Requirements

You need Go and PostgreSQL to run this application.

## Installation

```sh
git clone https://github.com/angelofallars/chirpy.git
cd chirpy
go run .
```

## Environment

Chirpy expects the following environment variables:

```env
DB_URL="Your PostgreSQL URL"
PLATFORM="dev" # if this is not 'dev', 'POST /admin/reset' will be disabled
JWT_SECRET=""
POLKA_KEY=""
```
