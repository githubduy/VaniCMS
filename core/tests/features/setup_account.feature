@core @setup
Feature: First-run setup needs only an account and a password

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin

  Scenario: The setup page starts with the account admin
    Then the setup page starts the account field with "admin"

  Scenario: The first admin logs in with the account name, not the email
    When the first admin is created with only the account "admin" and the password "correct horse 42"
    And a new browser logs in as "admin" with "correct horse 42"
    Then I am redirected to "/admin"
