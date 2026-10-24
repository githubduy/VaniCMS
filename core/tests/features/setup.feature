@core @setup
Feature: First-run setup wizard (journey 00:25 → 01:30)

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin

  Scenario: Every page sends a new install to setup
    When I visit "/"
    Then I am redirected to "/setup"

  Scenario: Owner completes setup
    When I create the admin "Lan" "owner@example.com" with password "correct horse 42"
    And I choose the site type "webshop"
    And I choose the theme "market"
    Then I am redirected to "/admin"
    And GET "/" returns 200 containing "/theme/market/theme.css"
    And GET "/setup" returns 404 containing "not found"

  Scenario: A weak password is refused
    When I create the admin "Lan" "owner@example.com" with password "short"
    Then the response status is 422

  Scenario: A stranger cannot continue someone else's setup
    When I create the admin "Lan" "owner@example.com" with password "correct horse 42"
    And a different browser chooses the site type "webshop"
    Then the response status is 403

  Scenario: Coming-soon site types are refused
    When I create the admin "Lan" "owner@example.com" with password "correct horse 42"
    And I choose the site type "news"
    Then the response status is 422
