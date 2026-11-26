@shop @quote
Feature: Custom quote as a spreadsheet

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: The owner downloads a custom quote for a customer
    Then the owner downloads a custom quote for "Công ty ABC"

  Scenario: A quote without any item is refused
    Then the owner tries a custom quote for "Công ty ABC" with no items
