@core @plugins
Feature: Plugins run as separate processes

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: The shop plugin serves its own route through the core
    Then GET "/shop" returns 200 containing "Welcome to our shop"

  Scenario: The core restarts a crashed plugin
    When the shop plugin process is killed
    Then within 5 seconds GET "/shop" returns 200 containing "Welcome to our shop"

  Scenario: Visitors cannot reach the plugin socket without the core
    Then the shop plugin rejects a request without the core token
