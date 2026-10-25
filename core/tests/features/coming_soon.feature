@core @comingsoon
Feature: Parts still marked coming soon are checked in every run

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: Every storefront address shows the coming soon page until the store is published
    Then the storefront is still coming soon

  Scenario: Visitors see the store only after the owner publishes it
    Given the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    When the store is published
    Then a visitor sees "/shop" with status 200 containing "T-shirt"
