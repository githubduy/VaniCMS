@core @auth
Feature: Admin login

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: Owner logs in with the right password
    When a new browser logs in as "owner@example.com" with "correct horse 42"
    Then I am redirected to "/admin"

  Scenario: Wrong password is refused
    When a new browser logs in as "owner@example.com" with "wrong password!!"
    Then the response status is 401

  Scenario: Five wrong passwords lock the account for 15 minutes
    When a new browser fails to log in as "owner@example.com" 5 times
    And a new browser logs in as "owner@example.com" with "correct horse 42"
    Then the response status is 429
