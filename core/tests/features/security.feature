@core @security
Feature: Security basics

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: Every response carries security headers
    When I visit "/login"
    Then the response has header "X-Frame-Options" containing "DENY"
    And the response has header "Content-Security-Policy" containing "frame-ancestors 'none'"
    And the response has header "X-Content-Type-Options" containing "nosniff"

  Scenario: Every POST form carries the CSRF token
    Then GET "/login" returns 200 containing "name=\"csrf\""
    And GET "/login" returns 200 containing "name=\"csrf-token\""

  Scenario: A form post without the CSRF token is refused
    When a visitor posts to "/login" without a token
    Then the response status is 403
