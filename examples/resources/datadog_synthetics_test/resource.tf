# Example Usage (Synthetics API test)
# Create a new Datadog Synthetics API/HTTP test on https://www.example.org
resource "datadog_synthetics_test" "test_uptime" {
  name      = "An Uptime test on example.org"
  type      = "api"
  subtype   = "http"
  status    = "live"
  message   = "Notify @pagerduty"
  locations = ["aws:eu-central-1"]
  tags      = ["foo:bar", "foo", "env:test"]

  request_definition {
    method = "GET"
    url    = "https://www.example.org"
  }

  request_headers = {
    Content-Type = "application/json"
  }

  assertion {
    type     = "statusCode"
    operator = "is"
    target   = "200"
  }

  options_list {
    tick_every = 900
    retry {
      count    = 2
      interval = 300
    }
    monitor_options {
      renotify_interval = 120
    }
  }
}


# Example Usage (Authenticated API test)
# Create a new Datadog Synthetics API/HTTP test on https://www.example.org
resource "datadog_synthetics_test" "test_api" {
  name      = "An API test on example.org"
  type      = "api"
  subtype   = "http"
  status    = "live"
  message   = "Notify @pagerduty"
  locations = ["aws:eu-central-1"]
  tags      = ["foo:bar", "foo", "env:test"]

  request_definition {
    method = "GET"
    url    = "https://www.example.org"
  }

  request_headers = {
    Content-Type   = "application/json"
    Authentication = "Token: 1234566789"
  }

  assertion {
    type     = "statusCode"
    operator = "is"
    target   = "200"
  }

  options_list {
    tick_every = 900
    retry {
      count    = 2
      interval = 300
    }
    monitor_options {
      renotify_interval  = 120
      escalation_message = "test escalation message"
    }
  }
}


# Example Usage (Synthetics SSL test)
# Create a new Datadog Synthetics API/SSL test on example.org
resource "datadog_synthetics_test" "test_ssl" {
  name      = "An API test on example.org"
  type      = "api"
  subtype   = "ssl"
  status    = "live"
  message   = "Notify @pagerduty"
  locations = ["aws:eu-central-1"]
  tags      = ["foo:bar", "foo", "env:test"]

  request_definition {
    host = "example.org"
    port = "443"
  }

  assertion {
    type     = "certificate"
    operator = "isInMoreThan"
    target   = 30
  }

  options_list {
    tick_every         = 900
    accept_self_signed = true
  }
}


# Example Usage (Synthetics TCP test)
# Create a new Datadog Synthetics API/TCP test on example.org
resource "datadog_synthetics_test" "test_tcp" {
  name      = "An API test on example.org"
  type      = "api"
  subtype   = "tcp"
  status    = "live"
  message   = "Notify @pagerduty"
  locations = ["aws:eu-central-1"]
  tags      = ["foo:bar", "foo", "env:test"]

  request_definition {
    host = "example.org"
    port = "443"
  }

  assertion {
    type     = "responseTime"
    operator = "lessThan"
    target   = 2000
  }

  config_variable {
    type = "global"
    name = "MY_GLOBAL_VAR"
    id   = "76636cd1-82e2-4aeb-9cfe-51366a8198a2"
  }

  options_list {
    tick_every = 900
  }
}


# Example Usage (Synthetics DNS test)
# Create a new Datadog Synthetics API/DNS test on example.org
resource "datadog_synthetics_test" "test_dns" {
  name      = "An API test on example.org"
  type      = "api"
  subtype   = "dns"
  status    = "live"
  message   = "Notify @pagerduty"
  locations = ["aws:eu-central-1"]
  tags      = ["foo:bar", "foo", "env:test"]

  request_definition {
    host = "example.org"
  }

  assertion {
    type     = "recordSome"
    operator = "is"
    property = "A"
    target   = "0.0.0.0"
  }

  options_list {
    tick_every = 900
  }
}

# Example Usage (Synthetics ICMP test)
# Create a new Datadog Synthetics ICMP test on example.org
resource "datadog_synthetics_test" "test_api_icmp" {
  name      = "ICMP Test on example.com"
  type      = "api"
  subtype   = "icmp"
  status    = "live"
  locations = ["aws:eu-central-1"]
  tags      = ["foo:bar", "foo", "env:test"]

  request_definition {
    host                    = "example.com"
    no_saving_response_body = "false"
    number_of_packets       = "1"
    persist_cookies         = "false"
    should_track_hops       = "false"
    timeout                 = "0"
  }

  assertion {
    operator = "is"
    target   = "0"
    type     = "packetLossPercentage"
  }

  assertion {
    operator = "lessThan"
    property = "avg"
    target   = "1000"
    type     = "latency"
  }

  assertion {
    operator = "moreThanOrEqual"
    target   = "1"
    type     = "packetsReceived"
  }
  options_list {
    tick_every = 900
    retry {
      count    = 2
      interval = 300
    }
    monitor_options {
      renotify_interval = 120
    }
  }
}


# Example Usage (Synthetics Multistep API test)
# Create a new Datadog Synthetics Multistep API test
resource "datadog_synthetics_test" "test_multi_step" {
  name      = "Multistep API test"
  type      = "api"
  subtype   = "multi"
  status    = "live"
  locations = ["aws:eu-central-1"]
  tags      = ["foo:bar", "foo", "env:test"]

  api_step {
    name    = "An API test on example.org"
    subtype = "http"

    assertion {
      type     = "statusCode"
      operator = "is"
      target   = "200"
    }

    request_definition {
      method = "GET"
      url    = "https://www.example.org"
    }

    request_headers = {
      Content-Type   = "application/json"
      Authentication = "Token: 1234566789"
    }
  }

  api_step {
    name    = "An API test on example.org"
    subtype = "http"

    assertion {
      type     = "statusCode"
      operator = "is"
      target   = "200"
    }

    request_definition {
      method = "GET"
      url    = "http://example.org"
    }
  }

  api_step {
    name    = "A gRPC health check on example.org"
    subtype = "grpc"

    assertion {
      type     = "grpcMetadata"
      operator = "is"
      property = "X-Header"
      target   = "test"
    }

    request_definition {
      host      = "example.org"
      port      = "443"
      call_type = "healthcheck"
      service   = "greeter.Greeter"
    }
  }

  api_step {
    name    = "A gRPC behavior check on example.org"
    subtype = "grpc"

    assertion {
      type     = "grpcHealthcheckStatus"
      operator = "is"
      target   = "1"
    }

    request_definition {
      host      = "example.org"
      port      = "443"
      call_type = "unary"
      service   = "greeter.Greeter"
      method    = "SayHello"
      message   = "{\"name\": \"John\"}"

      plain_proto_file = <<EOT
syntax = "proto3";

package greeter;

// The greeting service definition.
service Greeter {
  // Sends a greeting
  rpc SayHello (HelloRequest) returns (HelloReply) {}
}

// The request message containing the user's name.
message HelloRequest {
  string name = 1;
}

// The response message containing the greetings
message HelloReply {
  string message = 1;
}
EOT      
    }
  }

  options_list {
    tick_every         = 900
    accept_self_signed = true
  }
}


# Example Usage (Synthetics MCP API test)
# Create a new Datadog Synthetics Multistep API test against an MCP server
resource "datadog_synthetics_test" "test_mcp" {
  name      = "MCP API test"
  type      = "api"
  subtype   = "multi"
  status    = "live"
  locations = ["aws:eu-central-1"]
  tags      = ["foo:bar", "env:test"]

  api_step {
    name    = "Initialize MCP session"
    subtype = "mcp"

    assertion {
      type     = "statusCode"
      operator = "is"
      target   = "200"
    }

    assertion {
      type = "mcpRespectsSpecification"
    }

    assertion {
      type     = "mcpServerCapabilities"
      operator = "contains"
      target_mcp_capabilities {
        capabilities = ["tools"]
      }
    }

    request_definition {
      url                  = "https://example.org/mcp"
      call_type            = "init"
      mcp_protocol_version = "2025-06-18"
    }

    request_headers = {
      "api-key" = "YOUR-API-KEY"
    }
  }

  api_step {
    name    = "List MCP tools"
    subtype = "mcp"

    assertion {
      type     = "statusCode"
      operator = "is"
      target   = "200"
    }

    assertion {
      type     = "mcpToolCount"
      operator = "moreThan"
      target   = "0"
    }

    assertion {
      type     = "mcpToolNameLength"
      operator = "lessThan"
      target   = "64"
    }

    request_definition {
      url                  = "https://example.org/mcp"
      call_type            = "tool_list"
      mcp_protocol_version = "2025-06-18"
    }

    request_headers = {
      "api-key" = "YOUR-API-KEY"
    }
  }

  api_step {
    name    = "Call MCP search tool"
    subtype = "mcp"

    assertion {
      type     = "responseTime"
      operator = "lessThan"
      target   = "5000"
    }

    assertion {
      type = "mcpRespectsSpecification"
    }

    request_definition {
      url                  = "https://example.org/mcp"
      call_type            = "tool_call"
      mcp_protocol_version = "2025-06-18"
      tool_name            = "search"
      tool_args            = jsonencode({ query = "datadog synthetics", limit = 5 })
    }

    request_headers = {
      "api-key" = "YOUR-API-KEY"
    }
  }

  options_list {
    tick_every = 900
  }
}


# Example Usage (Synthetics Browser test)
# Create a new Datadog Synthetics Browser test starting on https://www.example.org
resource "datadog_synthetics_test" "test_browser" {
  name       = "A Browser test on example.org"
  type       = "browser"
  status     = "paused"
  message    = "Notify @qa"
  device_ids = ["laptop_large"]
  locations  = ["aws:eu-central-1"]
  tags       = []

  request_definition {
    method = "GET"
    url    = "https://www.example.org"
  }

  browser_step {
    name = "Check current url"
    type = "assertCurrentUrl"
    params {
      check = "contains"
      value = "datadoghq"
    }
  }

  # Steps that interact with an element (click, typeText, hover, assertElementContent, ...)
  # need a locator: set either `element_user_locator` (your own CSS or XPath selector)
  # or `element` (an element recorded with the browser test recorder).
  browser_step {
    name = "Click on the login button"
    type = "click"
    params {
      element_user_locator {
        fail_test_on_cannot_locate = true
        value {
          type  = "css"
          value = "#login-button"
        }
      }
    }
  }

  browser_step {
    name = "Type a username"
    type = "typeText"
    params {
      value = "john.doe"
      element_user_locator {
        value {
          type  = "xpath"
          value = "//input[@name='username']"
        }
      }
    }
  }

  browser_step {
    name = "Click on the submit button"
    type = "click"
    params {
      # `element` is a JSON string holding an element recorded with the browser
      # test recorder, including its `multiLocator`.
      element = jsonencode({
        "multiLocator" : {
          "ab" : "/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"button\"][1]",
          "co" : "[{\"text\":\"submit\",\"textType\":\"directText\"}]"
        }
      })
    }
  }

  browser_step {
    name = "Test a downloaded file"
    type = "assertFileDownload"
    params {
      file = jsonencode(
        {
          md5 = "abcdef1234567890" // MD5 hash of the file
          sizeCheck = {
            type = "equals" // "equals", "greater", "greaterEquals", "lower", 
            // "lowerEquals", "notEquals", "between"
            value = 1
            // min   = 1      // only used for "between"
            // max   = 1      // only used for "between"
          }
          nameCheck = {
            type = "contains" // "contains", "equals", "isEmpty", "matchRegex", 
            // "notContains", "notIsEmpty", "notEquals", 
            // "notStartsWith", "startsWith"
            value = ".xls"
          }
        }
      )
    }
  }

  browser_step {
    name = "Upload a file"
    type = "uploadFiles"
    params {
      files = jsonencode([{
        name    = "hello.txt"   // Name of the file
        size    = 11            // Size of the file in bytes
        content = "Hello world" // Content of the file
      }])
      element_user_locator {
        value {
          type  = "css"
          value = "#simple-file-upload"
        }
      }
    }
  }

  browser_step {
    name = "Test sending http requests"
    type = "assertRequests"
    params {
      requests = jsonencode(
        {
          count = {
            type = "equals" // "equals", "greater", "greaterEquals", "lower", 
            // "lowerEquals", "notEquals", "between"
            value = 1
            // min   = 1      // only used for "between"
            // max   = 1      // only used for "between"
          }
          url = "https://www.example.org"
        }
      )
    }
  }

  browser_step {
    name = "Run api test"
    type = "runApiTest"
    params {
      request = jsonencode({
        config = {
          assertions = [
            {
              type     = "statusCode",
              operator = "is",
              target   = 200
            }
          ],
          request = {
            method = "GET",
            url    = "https://example.com"
          }
        },
        options = {},
        subtype = "http"
      })
    }
  }

  browser_step {
    name = "Drag element to target"
    type = "drag"
    params {
      element_user_locator {
        value {
          type  = "css"
          value = "#drag-source"
        }
      }
      drag_drop_options {
        delay = 120
        offset {
          x = 100
          y = 100
        }
      }
    }
  }

  browser_step {
    name = "Drop on target"
    type = "drop"
    params {
      element_user_locator {
        value {
          type  = "css"
          value = "#drop-target"
        }
      }
      drag_drop_options {
        delay = 100
      }
    }
  }

  browser_step {
    name = "Check that the video keeps playing"
    type = "assertVideoPlaying"
    params {
      element_user_locator {
        value {
          type  = "css"
          value = "video"
        }
      }
      keep_playing_for       = 10
      freeze_threshold       = 1.5
      fail_on_request_errors = true
      allowed_request_errors = 2
      request_url_pattern    = "\\.m3u8"
    }
  }

  browser_variable {
    type    = "text"
    name    = "MY_PATTERN_VAR"
    pattern = "{{numeric(3)}}"
    example = "597"
  }

  browser_variable {
    type    = "email"
    name    = "MY_EMAIL_VAR"
    pattern = "jd8-afe-ydv.{{ numeric(10) }}@synthetics.dtdg.co"
    example = "jd8-afe-ydv.4546132139@synthetics.dtdg.co"
  }

  browser_variable {
    type = "global"
    name = "MY_GLOBAL_VAR"
    id   = "76636cd1-82e2-4aeb-9cfe-51366a8198a2"
  }

  options_list {
    tick_every = 3600
  }
}

# Example Usage (Synthetics Mobile test)
# Create a new Datadog Synthetics Mobile test starting on https://www.example.org
resource "datadog_synthetics_test" "test_mobile" {
  type    = "mobile"
  name    = "A Mobile test on example.org"
  status  = "paused"
  message = "Notify @datadog.user"
  tags    = ["foo:bar", "baz"]
  config_variable {
    example = "123"
    name    = "VARIABLE_NAME"
    pattern = "{{numeric(3)}}"
    type    = "text"
    secure  = false
  }
  config_initial_application_arguments = {
    test_process_argument = "test1"
  }
  device_ids = ["synthetics:mobile:device:apple_iphone_14_plus_ios_16"]
  locations  = ["aws:eu-central-1"]
  mobile_options_list {
    min_failure_duration = 0
    retry {
      count    = 0
      interval = 300
    }
    tick_every = 43200
    scheduling {
      timeframes {
        day  = 5
        from = "07:00"
        to   = "16:00"
      }
      timeframes {
        day  = 7
        from = "07:00"
        to   = "16:00"
      }
      timezone = "UTC"
    }
    monitor_name = "mobile-test-monitor"
    monitor_options {
      renotify_interval        = 10
      escalation_message       = "test escalation message"
      renotify_occurrences     = 3
      notification_preset_name = "show_all"
    }
    monitor_priority = 5
    ci {
      execution_rule = "blocking"
    }
    default_step_timeout      = 10
    device_ids                = ["synthetics:mobile:device:apple_iphone_14_plus_ios_16"]
    no_screenshot             = true
    allow_application_crash   = false
    disable_auto_accept_alert = true
    mobile_application {
      application_id = "5f055d15-0000-aaaa-zzzz-6739f83346aa"
      reference_id   = "434d4719-0000-aaaa-zzzz-31082b544718"
      reference_type = "version"
    }
  }
  mobile_step {
    name = "Tap on StaticText \"Tap\""
    params {
      element {
        context       = "NATIVE_APP"
        view_name     = "StaticText"
        context_type  = "native"
        text_content  = "Tap"
        multi_locator = {}
        relative_position {
          x = 0.07256155303030302
          y = 0.41522381756756754
        }
        user_locator {
          fail_test_on_cannot_locate = false
          values {
            type  = "id"
            value = "some_id"
          }
        }
        element_description = "<XCUIElementTypeStaticText value=\"Tap\" name=\"Tap\" label=\"Tap\">"
      }
    }
    timeout              = 100
    type                 = "tap"
    allow_failure        = false
    is_critical          = true
    no_screenshot        = false
    has_new_step_element = false
  }

  mobile_step {
    name = "Test View \"Tap\" content"
    params {
      check = "contains"
      value = "Tap"
      element {
        context       = "NATIVE_APP"
        view_name     = "View"
        context_type  = "native"
        text_content  = "Tap"
        multi_locator = {}
        relative_position {
          x = 0.27660448306074764
          y = 0.6841517857142857
        }
        user_locator {
          fail_test_on_cannot_locate = false
          values {
            type  = "id"
            value = "some_id"
          }
        }
        element_description = "<XCUIElementTypeOther name=\"Tap\" label=\"Tap\">"
      }
    }
    timeout              = 100
    type                 = "assertElementContent"
    allow_failure        = false
    is_critical          = true
    no_screenshot        = false
    has_new_step_element = false
  }
}


# Example Usage (GRPC API behavior check test)
# Create a new Datadog GRPC API test calling host example.org on port 443
# targeting service `greeter.Greeter` with the method `SayHello`
# and the message {"name": "John"}
resource "datadog_synthetics_test" "test_grpc_unary" {
  name      = "GRPC API behavior check test"
  type      = "api"
  subtype   = "grpc"
  status    = "live"
  locations = ["aws:eu-central-1"]
  tags      = ["foo:bar", "foo", "env:test"]

  request_definition {
    host      = "example.org"
    port      = "443"
    call_type = "unary"
    service   = "greeter.Greeter"
    method    = "SayHello"
    message   = "{\"name\": \"John\"}"

    plain_proto_file = <<EOT
syntax = "proto3";

package greeter;

// The greeting service definition.
service Greeter {
  // Sends a greeting
  rpc SayHello (HelloRequest) returns (HelloReply) {}
}

// The request message containing the user's name.
message HelloRequest {
  string name = 1;
}

// The response message containing the greetings
message HelloReply {
  string message = 1;
}
EOT
  }

  request_metadata = {
    header = "value"
  }

  assertion {
    type     = "responseTime"
    operator = "lessThan"
    target   = "2000"
  }

  assertion {
    operator = "is"
    type     = "grpcHealthcheckStatus"
    target   = 1
  }

  assertion {
    operator = "is"
    type     = "grpcProto"
    target   = "proto target"
  }

  assertion {
    operator = "is"
    property = "property"
    type     = "grpcMetadata"
    target   = "123"
  }

  options_list {
    tick_every = 900
  }
}

# Example Usage (GRPC API health check test)
# Create a new Datadog GRPC API test calling host example.org on port 443
# testing the overall health of the service
resource "datadog_synthetics_test" "test_grpc_health" {
  name      = "GRPC API health check test"
  type      = "api"
  subtype   = "grpc"
  status    = "live"
  locations = ["aws:eu-central-1"]
  tags      = ["foo:bar", "foo", "env:test"]

  request_definition {
    host      = "example.org"
    port      = "443"
    call_type = "healthcheck"
    service   = "greeter.Greeter"
  }

  assertion {
    type     = "responseTime"
    operator = "lessThan"
    target   = "2000"
  }

  assertion {
    operator = "is"
    type     = "grpcHealthcheckStatus"
    target   = 1
  }

  options_list {
    tick_every = 900
  }
}

# Example Usage (TCP Network Path Test)
# Create a new Datadog TCP Network Path test to example.com on port 443
# using the TCP traceroute strategy "syn"
resource "datadog_synthetics_test" "network_tcp" {
  name      = "TCP Network Path Test"
  type      = "network"
  subtype   = "tcp"
  status    = "live"
  message   = "Notify @pagerduty"
  locations = ["aws:eu-central-1"]
  tags      = ["foo:bar", "foo", "env:test"]

  request_definition {
    host               = "example.com"
    port               = "443"
    e2e_queries        = 5
    max_ttl            = 30
    traceroute_queries = 3
    tcp_method         = "syn"
    timeout            = 10
  }

  assertion {
    type     = "latency"
    operator = "lessThan"
    property = "avg"
    target   = 200
  }

  assertion {
    type     = "latency"
    operator = "lessThan"
    property = "max"
    target   = 500
  }

  assertion {
    type     = "jitter"
    operator = "lessThan"
    target   = 50
  }

  assertion {
    type     = "packetLossPercentage"
    operator = "lessThan"
    target   = 0.5
  }

  assertion {
    type     = "multiNetworkHop"
    operator = "lessThan"
    property = "max"
    target   = 20
  }

  options_list {
    tick_every = 900
    retry {
      count    = 2
      interval = 300
    }
    monitor_options {
      renotify_interval = 120
    }
  }
}

# Example Usage (UDP Network Path Test)
# Create a new Datadog UDP Network Path test to example.com on port 53
resource "datadog_synthetics_test" "network_udp" {
  name      = "UDP Network Path Test"
  type      = "network"
  subtype   = "udp"
  status    = "live"
  message   = "Notify @pagerduty"
  locations = ["aws:eu-central-1"]
  tags      = ["foo:bar", "foo", "env:test"]

  request_definition {
    host               = "example.com"
    port               = "53"
    e2e_queries        = 5
    max_ttl            = 30
    traceroute_queries = 3
    timeout            = 10
  }

  assertion {
    type     = "latency"
    operator = "lessThan"
    property = "avg"
    target   = 100.2
  }

  assertion {
    type     = "jitter"
    operator = "lessThan"
    target   = 20
  }

  assertion {
    type     = "packetLossPercentage"
    operator = "lessThan"
    target   = 0.1
  }

  options_list {
    tick_every = 900
    retry {
      count    = 2
      interval = 300
    }
    monitor_options {
      renotify_interval = 120
    }
  }
}

# Example Usage (ICMP Network Path Test)
# Create a new Datadog ICMP Network Path test to example.com
resource "datadog_synthetics_test" "network_icmp" {
  name      = "ICMP Network Path Test"
  type      = "network"
  subtype   = "icmp"
  status    = "live"
  message   = "Notify @pagerduty"
  locations = ["aws:eu-central-1"]
  tags      = ["foo:bar", "foo", "env:test"]

  request_definition {
    host               = "example.com"
    e2e_queries        = 5
    max_ttl            = 30
    traceroute_queries = 3
    timeout            = 10
  }

  assertion {
    type     = "latency"
    operator = "lessThan"
    property = "avg"
    target   = 150
  }

  assertion {
    type     = "latency"
    operator = "lessThan"
    property = "max"
    target   = 300
  }

  assertion {
    type     = "jitter"
    operator = "lessThan"
    target   = 30
  }

  assertion {
    type     = "packetLossPercentage"
    operator = "lessThan"
    target   = 0.5
  }

  assertion {
    type     = "multiNetworkHop"
    operator = "lessThan"
    property = "avg"
    target   = 15
  }

  options_list {
    tick_every = 900
    retry {
      count    = 2
      interval = 300
    }
    monitor_options {
      renotify_interval = 120
    }
  }
}
