@core @plugins
Feature: Plugin dependencies, theme copies of plugin templates and the Module Manager

  Scenario: A plugin runs when the plugin it needs runs too
    Given an empty data folder
    And VaniCMS starts with the sample plugins
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published
    When a visitor opens "/companion"
    Then the page contains "Plugin card"

  Scenario: A plugin waits when the plugin it needs is missing
    Given an empty data folder
    And VaniCMS starts with the companion plugin only
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published
    When a visitor opens "/companion"
    Then the response status is 404
    When I visit "/admin/plugins"
    Then the Module Manager shows that "companion" waits for "hooktest"

  Scenario: A plugin waits when the plugin it needs is switched off
    Given an empty data folder
    And VaniCMS starts with the sample plugins
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published
    When the owner switches off the plugin "hooktest" in the Module Manager
    And VaniCMS restarts
    And a visitor opens "/companion"
    Then the response status is 404

  Scenario: The active theme replaces the card of a plugin
    Given an empty data folder
    And VaniCMS starts with the sample plugins
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published
    And the market theme replaces the card of the companion plugin
    When a visitor opens "/companion"
    Then the page contains "Themed card"

  Scenario: The Module Manager lists the hooks each plugin listens to
    Given an empty data folder
    And VaniCMS starts with the sample plugins
    And setup is completed
    When I visit "/admin/plugins"
    Then the Module Manager lists the hook "page.title" for "hooktest"

  Scenario: The active theme replaces the product list of the shop
    Given an empty data folder
    And VaniCMS starts with the sample plugins
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published
    And the market theme replaces the shop list page
    When a visitor opens "/shop"
    Then the page contains "Themed shop"
