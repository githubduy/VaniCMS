@core @api_tokens
Feature: API tokens for extensions

  Extensions call /api/v1 with a bearer token. The owner creates the token with the scopes it needs, sees it once,
  and can revoke it. The core checks the token and passes the scopes on to the plugin that serves the route.

  Background:
    Given an empty data folder
    And VaniCMS starts with the API sample plugin
    And setup is completed

  Scenario: The owner creates a token, sees it once, and the list does not show it again
    When the owner creates the API token "Front desk" with the scopes "stock:read"
    Then the response status is 200
    And the page shows the API token "Front desk"
    When the owner opens the API token list
    Then the response status is 200
    And the API token list shows "Front desk" but not its token
    And the database keeps only the hash of the API token "Front desk"

  Scenario: A token needs at least one scope
    When the owner creates the API token "Empty" with the scopes ""
    Then the response status is 422

  Scenario: A call to the API without a token gets 401 JSON
    When a client calls GET "/api/v1/echo" without a token
    Then the response status is 401
    And the response is a JSON error "unauthorized"

  Scenario: A wrong token gets 401 JSON
    When a client calls GET "/api/v1/echo" with the bearer token "vani_not-a-real-token"
    Then the response status is 401
    And the response is a JSON error "unauthorized"

  Scenario: A revoked token gets 401 JSON
    Given the owner creates the API token "Old" with the scopes "stock:read"
    And the owner revokes the API token "Old"
    When a client calls GET "/api/v1/echo" with the API token "Old"
    Then the response status is 401
    And the response is a JSON error "unauthorized"

  Scenario: A valid token reaches the plugin with its own scopes and id
    Given the owner creates the API token "Till" with the scopes "stock:read,orders:read"
    When a client calls GET "/api/v1/echo" with the API token "Till"
    Then the response status is 200
    And the plugin saw scopes "stock:read,orders:read" and the token id of the API token "Till"
    And the API token "Till" has been used

  Scenario: Scope and token headers sent by the caller are removed before the plugin sees them
    Given the owner creates the API token "Till" with the scopes "stock:read"
    When a client calls GET "/api/v1/echo" with the API token "Till" and the header "X-Vani-Api-Scopes" set to "orders:write,stock:write"
    Then the response status is 200
    And the plugin saw scopes "stock:read" and the token id of the API token "Till"

  Scenario: A forged token id header is removed too
    Given the owner creates the API token "Till" with the scopes "stock:read"
    When a client calls GET "/api/v1/echo" with the API token "Till" and the header "X-Vani-Api-Token" set to "999"
    Then the response status is 200
    And the plugin saw scopes "stock:read" and the token id of the API token "Till"

  Scenario: A scope header sent to an ordinary plugin page never reaches the plugin
    When the owner visits "/echo" with the header "X-Vani-Api-Scopes" set to "orders:write"
    Then the response status is 200
    And the plugin saw no scopes and no token id

  Scenario: The owner can open the API token page
    Then GET "/admin/api-tokens" returns 200 containing "API tokens"

  Scenario: An editor cannot open the API token page
    When the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    And the editor logs in with "editor@example.com" and "editor pass 42"
    Then the editor opens "/admin/api-tokens" and gets 403
