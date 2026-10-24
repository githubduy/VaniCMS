@shop @pricing
Feature: Prices and stock of products and their sizes

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: A product without sizes refuses more than its stock
    Given the shop has the product "Mug" priced "50000" with no sizes and stock 5
    And the store is published
    When the owner saves the product "Mug" with price "50000" and stock "1"
    And a visitor adds 2 of "Mug" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    Then the response status is 409

  Scenario: Changing the price of a product without sizes changes what the customer pays
    Given the shop has the product "Mug" priced "50000" with no sizes and stock 5
    And the store is published
    When the owner saves the product "Mug" with price "80000" and stock "5"
    And a visitor adds 1 of "Mug" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    Then the order total is "80,000 ₫"

  Scenario: A size without its own price follows the shared price
    Given the shop has the product "Shirt" priced "50000" with sizes "S, M" and stock 5
    And the store is published
    When the owner saves the product "Shirt" with price "60000" and stock "5"
    And a visitor adds 1 of "Shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    Then the order total is "60,000 ₫"

  Scenario: A size with its own price keeps it when the shared price changes
    Given the shop has the product "Shirt" priced "50000" with sizes "S, M" and stock 5
    And the store is published
    When the owner saves the product "Shirt" with price "50000" and stock "5" and the size "M" priced "70000"
    And the owner saves the product "Shirt" with price "60000" and stock "5"
    And a visitor adds 1 of "Shirt" size "M" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    Then the order total is "70,000 ₫"

  Scenario: Stock sold on one size stays with that size when the shared stock changes
    Given the shop has the product "Shirt" priced "50000" with sizes "S, M" and stock 5
    And the store is published
    When a visitor adds 2 of "Shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    And the owner saves the product "Shirt" with price "50000" and stock "10"
    Then the stock of "Shirt" size "S" is 3
    And the stock of "Shirt" size "M" is 10
