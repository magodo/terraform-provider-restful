package provider_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/magodo/terraform-provider-restful/internal/acceptance"
)

type codeServerOperation struct {
	url string
}

func newCodeServerOperation(url string) codeServerOperation {
	return codeServerOperation{url: url}
}

func TestOperation_CodeServer_Empty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		return
	}))

	addr := "restful_operation.test"
	d := newCodeServerOperation(srv.URL)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acceptance.ProviderFactory(),
		Steps: []resource.TestStep{
			{
				Config: d.empty(),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("output"), knownvalue.Null()),
				},
			},
		},
	})
}

// https://github.com/magodo/terraform-provider-restful/issues/179
func TestOperation_CodeServer_EphemeralBodyEmptyResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	addr := "restful_operation.test"
	d := newCodeServerOperation(srv.URL)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acceptance.ProviderFactory(),
		Steps: []resource.TestStep{
			{
				Config: d.ephemeralBodyEmptyResponse(),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("output"), knownvalue.Null()),
				},
			},
			{
				Config: d.ephemeralBodyEmptyResponse(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestOperation_CodeServer_idBuilder(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "POST":
			w.Write([]byte(`{"id": 1}`))
			return
		case "GET":
			if !strings.HasSuffix(r.URL.Path, "/1") {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Write([]byte(`{"status": "OK"}`))
		case "DELETE":
			return
		}
	}))

	d := newCodeServerOperation(srv.URL)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acceptance.ProviderFactory(),
		Steps: []resource.TestStep{
			{
				Config: d.idBilder(),
			},
		},
	})
}

func TestOperation_CodeServer_HeaderQuery(t *testing.T) {
	addr := "restful_operation.test"

	mux := http.NewServeMux()
	srv := httptest.NewUnstartedServer(mux)
	mux.HandleFunc("POST /tests/1", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("type") != "operation" {
			w.WriteHeader(http.StatusBadRequest)
		}
		if r.URL.Query().Get("type") != "operation" {
			w.WriteHeader(http.StatusBadRequest)
		}
		return
	})
	mux.HandleFunc("DELETE /tests/1", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("type") != "delete" {
			w.WriteHeader(http.StatusBadRequest)
		}
		if r.URL.Query().Get("type") != "delete" {
			w.WriteHeader(http.StatusBadRequest)
		}
		return
	})
	srv.Start()
	d := newCodeServerOperation(srv.URL)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acceptance.ProviderFactory(),
		Steps: []resource.TestStep{
			{
				Config: d.headerquery(srv.URL),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("output"), knownvalue.Null()),
				},
			},
		},
	})
}

func TestOperation_CodeServer_HeaderQueryFromBody(t *testing.T) {
	addr := "restful_operation.test"

	mux := http.NewServeMux()
	srv := httptest.NewUnstartedServer(mux)
	var body []byte
	mux.HandleFunc("POST /tests/1", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("type") != "operation" {
			w.WriteHeader(http.StatusBadRequest)
		}
		if r.URL.Query().Get("type") != "operation" {
			w.WriteHeader(http.StatusBadRequest)
		}
		body, _ = io.ReadAll(r.Body)
		w.Write(body)
		return
	})
	mux.HandleFunc("DELETE /tests/1", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("type") != "delete_b" {
			w.WriteHeader(http.StatusBadRequest)
		}
		if r.URL.Query().Get("type") != "delete_b" {
			w.WriteHeader(http.StatusBadRequest)
		}
		return
	})
	srv.Start()
	d := newCodeServerOperation(srv.URL)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acceptance.ProviderFactory(),
		Steps: []resource.TestStep{
			{
				Config: d.headerqueryFromBody(srv.URL),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("output"), knownvalue.NotNull()),
				},
			},
		},
	})
}

func TestOperation_CodeServer_TolerateError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("result") {
		case "ok":
			w.Write([]byte(`{"id": "123"}`))
		case "json":
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"message": "access denied"}`))
		case "empty":
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	addr := "restful_operation.test"
	d := newCodeServerOperation(srv.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acceptance.ProviderFactory(),
		Steps: []resource.TestStep{
			{
				Config: d.tolerateError("json", false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("error"), knownvalue.Null()),
					},
				},
				ExpectError: regexp.MustCompile("Operation API returns 403"),
			},
			{
				Config: d.tolerateError("json", true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue(addr, tfjsonpath.New("error")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("error").AtMapKey("status_code"), knownvalue.Int64Exact(403)),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("error").AtMapKey("body").AtMapKey("message"), knownvalue.StringExact("access denied")),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("output"), knownvalue.Null()),
				},
			},
			{
				Config: d.tolerateError("json", true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				Config: d.tolerateError("ok", false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("error"), knownvalue.Null()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("error"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("output").AtMapKey("id"), knownvalue.StringExact("123")),
				},
			},
			{
				Config: d.tolerateError("empty", true),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("error").AtMapKey("status_code"), knownvalue.Int64Exact(404)),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("error").AtMapKey("body"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("output"), knownvalue.Null()),
				},
			},
		},
	})
}

func (d codeServerOperation) empty() string {
	return fmt.Sprintf(`
provider "restful" {
  base_url = %q
}

resource "restful_operation" "test" {
  path = "posts"
  method = "POST"
  body = null
}
`, d.url)
}

func (d codeServerOperation) ephemeralBodyEmptyResponse() string {
	return fmt.Sprintf(`
provider "restful" {
  base_url = %q
}

variable "secret" {
  type      = string
  sensitive = true
  ephemeral = true
  default   = "s3cr3t"
}

resource "restful_operation" "test" {
  path           = "/revoke"
  method         = "POST"
  body           = {}
  ephemeral_body = {
    token = var.secret
  }
}
`, d.url)
}

func (d codeServerOperation) idBilder() string {
	return fmt.Sprintf(`
provider "restful" {
  base_url = %q
}

resource "restful_operation" "test" {
  path 			= "foo"
  id_builder	= "bar/$(body.id)"
  method 		= "POST"
  poll = {
	status_locator = "body.status"
	status = {
		success = "OK"
	}
  }
}
`, d.url)
}

func (d codeServerOperation) headerquery(url string) string {
	return fmt.Sprintf(`
provider "restful" {
  base_url = %q
}

resource "restful_operation" "test" {
  path = "/tests/1"
  method = "POST"
  operation_header = {
  	type = "operation"
  }
  operation_query = {
  	type = ["operation"]
  }

  delete_path = "/tests/1"
  delete_method = "DELETE"
  delete_header = {
  	type = "delete"
  }
  delete_query = {
  	type = ["delete"]
  }

  body = {}
}
`, url)
}

func (d codeServerOperation) tolerateError(header string, tolerate bool) string {
	return fmt.Sprintf(`
provider "restful" {
  base_url = %q
}

resource "restful_operation" "test" {
  path   = "items"
  method = "GET"
  query = {
    result = [%q]
  }
  tolerate_error = %t
}
`, d.url, header, tolerate)
}

func (d codeServerOperation) headerqueryFromBody(url string) string {
	return fmt.Sprintf(`
provider "restful" {
  base_url = %q
}

resource "restful_operation" "test" {
  path = "/tests/1"
  method = "POST"
  delete_method = "DELETE"
  operation_header = {
  	type = "operation"
  }
  operation_query = {
  	type = ["operation"]
  }
  delete_header = {
  	type = "$(body.delete)"
  }
  delete_query = {
  	type = ["$(body.delete)"]
  }
  body = {
    delete = "delete_b"
  }
}
`, url)
}
