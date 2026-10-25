@core @comingsoon
Feature: The Web Shop choice in setup is coming soon until its plugin runs

  Scenario: Without the shop plugin the setup shows all three site types as coming soon
    Given an empty data folder
    And VaniCMS starts
    When I create the admin "Lan" "owner@example.com" with password "correct horse 42"
    Then the setup shows 3 coming soon parts

  Scenario: With the shop plugin only News and Business are still coming soon
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    When I create the admin "Lan" "owner@example.com" with password "correct horse 42"
    Then the setup shows 2 coming soon parts
