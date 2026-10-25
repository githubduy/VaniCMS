@shop @stock
Feature: Low stock: a level, a list and an email to the owner

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the shop has the product "Mug" priced "50000" with no sizes and stock 50
    And the store is published
    And the low-stock level is 4

  Scenario: The owner sees the products that are running low
    Given a visitor adds 2 of "T-shirt" size "M" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    Then GET "/admin/shop/products?low=1" returns 200 containing "T-shirt"
    And GET "/admin/shop/products?low=1" returns 200 not containing "Mug"
    And GET "/admin/shop/products" returns 200 containing "Low stock:"

  Scenario: The owner is emailed when a variant reaches the low-stock level
    Given a mail server is running
    And the owner sets up the mail server with security "none"
    When a visitor adds 2 of "T-shirt" size "M" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    Then within 10 seconds the mail server has a message to "owner@example.com" containing "Low stock"

  Scenario: An order that leaves plenty of stock is not reported
    Given the low-stock level is 2
    When a visitor adds 1 of "T-shirt" size "M" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    Then GET "/admin/shop/products?low=1" returns 200 not containing "T-shirt"

  Scenario: The owner sets the low-stock level in the store settings
    Then GET "/admin/shop/settings" returns 200 containing "name=\"low_stock\""
