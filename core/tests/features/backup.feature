@core @backup
Feature: Backup and restore

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: The owner downloads a backup and restores it on a fresh install
    When the owner downloads a backup
    Then the backup is a zip containing "site.db" and "manifest.json"
    When VaniCMS is stopped and its data folder is deleted
    And VaniCMS starts again in a new data folder
    And the owner restores the backup from the setup page
    And VaniCMS restarts
    Then GET "/shop" returns 200 containing "T-shirt"
    And the owner can log in with "owner@example.com" and "correct horse 42"

  Scenario: A zip that is not a VaniCMS backup is refused
    When the owner uploads a zip containing "notes.txt" as a backup
    Then the response status is 422

  Scenario: A backup entry that points outside the data folder is refused
    When the owner uploads a zip containing "../evil.txt" as a backup
    Then the response status is 422
