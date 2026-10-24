@core @publish
Feature: Publish the store (journey 04:10)

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: Visitors see a coming-soon page until the owner publishes
    Then a visitor sees "/shop" with status 503 containing "Coming soon"
    And the robots file blocks the whole site

  Scenario: Publishing needs at least one product
    When the owner tries to publish the store
    Then the response status is 422
    And GET "/admin" returns 200 containing "At least one product is published"

  Scenario: The owner publishes and the shop goes live
    Given the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    When the owner publishes the store
    Then a visitor sees "/shop" with status 200 containing "T-shirt"
    And the robots file lets search engines in
    And GET "/admin" returns 200 containing "Your store is live"
