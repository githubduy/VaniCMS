@core @modules
Feature: Module Manager: turning plugins on and off

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: The owner sees the plugins and the shop running
    Then GET "/admin/plugins" returns 200 containing "Running"
    And GET "/admin/plugins" returns 200 containing "shop"

  Scenario: Turning the shop off keeps the core working and removes the shop after a restart
    Then GET "/shop" returns 200 containing "T-shirt"
    When the owner turns the plugin "shop" off
    And VaniCMS restarts
    Then GET "/shop" returns 404 containing "Page not found"
    And GET "/" returns 200 containing "VaniCMS"
    And GET "/admin/plugins" returns 200 containing "Turned off"

  Scenario: The shop data is kept while the shop is off
    When the owner turns the plugin "shop" off
    And VaniCMS restarts
    Then the shop still has its products in the database

  Scenario: Turning the shop back on brings it back after a restart
    When the owner turns the plugin "shop" off
    And VaniCMS restarts
    And the owner turns the plugin "shop" on
    And VaniCMS restarts
    Then GET "/shop" returns 200 containing "T-shirt"

  Scenario: An editor cannot open the plugin list
    When the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    And the editor logs in with "editor@example.com" and "editor pass 42"
    Then the editor opens "/admin/plugins" and gets 403
