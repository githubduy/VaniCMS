@core
Feature: Run VaniCMS
  As a shop owner I start VaniCMS on a clean machine and it just works.

  Scenario: First start creates data and opens setup
    Given an empty data folder
    When VaniCMS starts
    Then the data folder contains "site.db" and "config.json"
    And GET "/setup" returns 200 containing "Create your admin account"
    And GET "/healthz" returns 200 containing "\"ok\":true"

  Scenario: Restart keeps data and does not re-run migrations
    Given an empty data folder
    When VaniCMS starts
    And VaniCMS restarts
    Then core migration "001_init.sql" is recorded once
