@shop @export
Feature: Shop exports: product and order lists as CSV

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: The owner downloads the product list with one row per variant
    When the owner downloads the product list as CSV
    Then the CSV has the header "product_id,product,category,status,sku,option,price,sale_price,stock"
    And the CSV contains "T-shirt" and "199000"

  Scenario: The owner downloads the orders as CSV
    Given a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    When the owner downloads the orders as CSV
    Then the CSV has the header "code,created_at,customer,phone,address,payment,status,currency,total"
    And the CSV contains "Minh" and "199000"

  Scenario: A visitor cannot download the product list
    When a visitor opens "/admin/shop/products.csv"
    Then I am redirected to "/login"
