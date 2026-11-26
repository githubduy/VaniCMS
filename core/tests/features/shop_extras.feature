@shop @storefront
Feature: Front page hero, featured products, staff notes and copying a product

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 9
    And the store is published

  Scenario: The front page opens with a hero banner and lists the featured products
    Given the product "T-shirt" is featured
    Then GET "/" returns 200 containing "Welcome to our shop"
    And GET "/" returns 200 containing "Featured"

  Scenario: A staff note is private to the owner
    Given the store charges shipping of "0" free from "0"
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    And the owner writes the private note "Call before delivery" on the order
    Then the owner sees "Call before delivery" on the order in the admin
    And the visitor does not see "Call before delivery" on the order page

  Scenario: Copying a product makes a draft with the same photos and price
    When the owner copies the product "T-shirt"
    Then there is a draft product "T-shirt (copy)"
