package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

func main() {
	sub := flag.String("sub", "", "subject")
	roles := flag.String("roles", "", "comma-separated roles")
	tenant := flag.String("tenant", "", "tenant")
	flag.Parse()
	if *sub == "" || *tenant == "" {
		fmt.Fprintln(os.Stderr, "sub and tenant are required")
		os.Exit(2)
	}
	secret := os.Getenv("B221_DEV_JWT_SECRET")
	if secret == "" {
		secret = "dev-only-change-me"
	}
	var roleList []string
	for _, role := range strings.Split(*roles, ",") {
		role = strings.TrimSpace(role)
		if role != "" {
			roleList = append(roleList, role)
		}
	}
	token, err := authn.Issue(secret, "b221-api", principal.Principal{
		Sub:    *sub,
		Tenant: *tenant,
		Roles:  roleList,
	}, time.Now().Add(time.Hour))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(token)
}
