@core @events
Feature: Events: the owner hears about a new order

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: The owner is emailed when a visitor places an order
    Given a mail server is running
    And the owner sets up the mail server with security "none"
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    Then within 10 seconds the mail server has a message to "owner@example.com" containing "New order"

  Scenario: An order is placed even when the mail server is not set up
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    Then the visitor sees the order page containing "Cash on delivery"
    And the outbox holds a message to "owner@example.com" containing "New order"
